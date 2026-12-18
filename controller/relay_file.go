package controller

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Only these fields are public. Never persist arbitrary upstream extensions,
// temporary download credentials, or the file body itself.
type fileObject struct {
	ID            string  `json:"id"`
	Object        string  `json:"object"`
	Bytes         int64   `json:"bytes"`
	CreatedAt     int64   `json:"created_at"`
	Filename      string  `json:"filename"`
	Purpose       string  `json:"purpose"`
	ExpiresAt     *int64  `json:"expires_at,omitempty"`
	Status        string  `json:"status,omitempty"`
	StatusDetails *string `json:"status_details,omitempty"`
}

func fileRequestError(c *gin.Context, status int, key string) {
	kind := "invalid_request_error"
	if status >= 500 {
		kind = "server_error"
	}
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"message": i18n.T(c, key), "type": kind, "code": key}})
}

// The upstream list is project-wide. Paginate locally so another token's
// metadata or cursor cannot be exposed, even on a shared upstream account.
func ListRelayFiles(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	order := c.DefaultQuery("order", "desc")
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "10000"))
	if err != nil || limit < 1 || limit > 10000 || (order != "asc" && order != "desc") {
		fileRequestError(c, 400, i18n.MsgFileInvalid)
		return
	}
	scope := middleware.FileScope(c)
	rows, err := scope.List(c.Request.Context(), c.Query("after"), c.Query("purpose"), order == "asc", limit)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		fileRequestError(c, 404, i18n.MsgFileNotFound)
		return
	}
	if err != nil {
		fileRequestError(c, 500, i18n.MsgDatabaseError)
		return
	}
	data := make([]common.RawMessage, min(len(rows), limit))
	result := gin.H{"object": "list", "has_more": len(rows) > limit, "first_id": nil, "last_id": nil}
	for i := range data {
		data[i] = common.RawMessage(rows[i].Metadata)
	}
	if len(data) > 0 {
		result["first_id"], result["last_id"] = rows[0].FileID, rows[len(data)-1].FileID
	}
	result["data"] = data
	c.JSON(http.StatusOK, result)
}

func RelayFile(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ctx := c.Request.Context()
	upload := c.Request.Method == http.MethodPost
	download := strings.HasSuffix(c.FullPath(), "/content")
	path := "/v1/files"
	var body io.Reader
	var ids map[string]bool
	if upload {
		mediaType, params, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" || c.GetHeader("Content-Encoding") != "" {
			fileRequestError(c, 400, i18n.MsgFileInvalid)
			return
		}
		body = c.Request.Body
	} else {
		id := c.Param("id")
		ids = map[string]bool{id: true}
		path += "/" + url.PathEscape(id)
		if download {
			path += "/content"
		}
	}

	target, apiErr := middleware.ResolveFileTarget(c, ids, "")
	if apiErr != nil {
		fileRequestError(c, apiErr.StatusCode, string(apiErr.GetErrorCode()))
		return
	}
	ch := target.Channel
	settings := ch.GetSetting()
	base := strings.TrimRight(ch.GetBaseURL(), "/")
	upstreamURL := relaycommon.GetFullRequestURL(base, path, ch.Type)
	req, err := http.NewRequestWithContext(ctx, c.Request.Method, upstreamURL, body)
	if err != nil {
		fileRequestError(c, 502, i18n.MsgFileUpstream)
		return
	}
	req.Header.Set("Authorization", "Bearer "+target.Key)
	if ch.Type == constant.ChannelTypeOpenAI && ch.OpenAIOrganization != nil && *ch.OpenAIOrganization != "" {
		req.Header.Set("OpenAI-Organization", *ch.OpenAIOrganization)
	}
	if upload {
		req.Header.Set("Content-Type", c.GetHeader("Content-Type"))
		req.ContentLength = c.Request.ContentLength
	}
	client, err := service.GetHttpClientWithProxySettings(settings.Proxy, settings)
	if err != nil {
		fileRequestError(c, 502, i18n.MsgFileUpstream)
		return
	}
	// Share the channel transport, but never follow redirects carrying a file or a key.
	relayClient := *client
	relayClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := relayClient.Do(req)
	if err != nil {
		if common.IsRequestBodyTooLargeError(err) {
			fileRequestError(c, 413, i18n.MsgFileTooLarge)
		} else {
			fileRequestError(c, 502, i18n.MsgFileUpstream)
		}
		return
	}
	defer resp.Body.Close()
	status := resp.StatusCode
	if status < 200 || status >= 300 {
		switch {
		case status == http.StatusNotFound && !upload:
			if !download {
				if err := model.DB.WithContext(ctx).Delete(&model.RelayFile{}, target.FileRowID).Error; err != nil {
					fileRequestError(c, 500, i18n.MsgDatabaseError)
					return
				}
			}
			fileRequestError(c, 404, i18n.MsgFileNotFound)
		case status == http.StatusRequestEntityTooLarge:
			fileRequestError(c, 413, i18n.MsgFileTooLarge)
		case status >= 400 && status < 500 && status != 401 && status != 403:
			fileRequestError(c, status, i18n.MsgFileInvalid)
		default:
			fileRequestError(c, 502, i18n.MsgFileUpstream)
		}
		return
	}
	if download {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Content-Disposition", "attachment")
		c.DataFromReader(status, resp.ContentLength, resp.Header.Get("Content-Type"), resp.Body, nil)
		return
	}

	const metadataLimit = 16 << 10
	raw, err := io.ReadAll(io.LimitReader(resp.Body, metadataLimit+1))
	if err != nil || len(raw) > metadataLimit {
		fileRequestError(c, 502, i18n.MsgFileUpstream)
		return
	}
	if c.Request.Method == http.MethodDelete {
		var deleted struct {
			ID      string `json:"id"`
			Deleted bool   `json:"deleted"`
		}
		if common.Unmarshal(raw, &deleted) != nil || deleted.ID != c.Param("id") || !deleted.Deleted {
			fileRequestError(c, 502, i18n.MsgFileUpstream)
			return
		}
		if err := model.DB.WithContext(ctx).Delete(&model.RelayFile{}, target.FileRowID).Error; err != nil {
			fileRequestError(c, 500, i18n.MsgDatabaseError)
			return
		}
		c.JSON(status, gin.H{"object": "file", "id": deleted.ID, "deleted": true})
		return
	}
	var file fileObject
	if common.Unmarshal(raw, &file) != nil || !model.ValidRelayFileID(file.ID) || (!upload && file.ID != c.Param("id")) || len(file.Purpose) > 64 {
		fileRequestError(c, 502, i18n.MsgFileUpstream)
		return
	}
	file.Object = "file"
	if file.CreatedAt == 0 {
		file.CreatedAt = time.Now().Unix()
	}
	var expiry int64
	if file.ExpiresAt != nil {
		expiry = *file.ExpiresAt
	} else if host := strings.ToLower(req.URL.Hostname()); host == "xiongxiongai.online" || strings.HasSuffix(host, ".xiongxiongai.online") {
		expiry = file.CreatedAt + 3600
		file.ExpiresAt = &expiry
	}
	metadata, err := common.Marshal(file)
	if err != nil {
		fileRequestError(c, 502, i18n.MsgFileUpstream)
		return
	}
	row := model.RelayFile{TokenID: c.GetInt("token_id"), UserID: c.GetInt("id"), FileID: file.ID, GroupName: target.Group,
		ChannelID: ch.Id, CredentialHash: target.CredentialHash, CreatedAt: file.CreatedAt, ExpiresAt: expiry, Purpose: file.Purpose, Metadata: string(metadata)}
	db := model.DB.WithContext(ctx)
	if upload {
		err = db.Create(&row).Error
	} else {
		err = db.Model(&model.RelayFile{}).Where("id = ?", target.FileRowID).Updates(map[string]any{"metadata": row.Metadata, "expires_at": expiry}).Error
	}
	if err != nil {
		fileRequestError(c, 500, i18n.MsgDatabaseError)
		return
	}
	c.Data(status, "application/json", metadata)
}
