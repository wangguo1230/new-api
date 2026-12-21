package service

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const (
	// reconcileUpstreamUnitRatesOptionKey stores the per-channel upstream unit
	// rate in the options table as {"<channel_id>": <rate>}. An upstream account
	// may credit a top-up at a multiple of the paid amount and bill usage at the
	// same multiple, so its readings must be divided by the rate to get USD.
	reconcileUpstreamUnitRatesOptionKey = "channel_reconcile.upstream_unit_rates"
	reconcileUpstreamUnitRateMax        = 1000
)

// ReconcileUnitRate is one channel's configured upstream unit rate.
type ReconcileUnitRate struct {
	ChannelId   int     `json:"channel_id"`
	ChannelName string  `json:"channel_name"`
	Rate        float64 `json:"rate"`
}

// ReconcileUnitRateChannel is a channel that can receive an upstream unit
// rate, with the upstream address a rate can be applied to in one batch.
type ReconcileUnitRateChannel struct {
	ChannelId   int    `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	BaseURL     string `json:"base_url"`
}

var reconcileUnitRateCache = struct {
	sync.Mutex
	raw   string
	rates map[int]float64
}{}

func validReconcileUnitRate(rate float64) bool {
	return rate > 0 && rate <= reconcileUpstreamUnitRateMax && !math.IsNaN(rate) && !math.IsInf(rate, 0)
}

// reconcileUpstreamUnitRates parses the stored rates and reuses the last parse
// while the stored option is unchanged. Invalid entries are dropped so a bad
// value can never break the ledger.
func reconcileUpstreamUnitRates() map[int]float64 {
	common.OptionMapRWMutex.RLock()
	raw := strings.TrimSpace(common.OptionMap[reconcileUpstreamUnitRatesOptionKey])
	common.OptionMapRWMutex.RUnlock()

	reconcileUnitRateCache.Lock()
	defer reconcileUnitRateCache.Unlock()
	if reconcileUnitRateCache.rates != nil && reconcileUnitRateCache.raw == raw {
		return reconcileUnitRateCache.rates
	}

	rates := make(map[int]float64)
	if raw != "" {
		var stored map[string]float64
		if err := common.UnmarshalJsonStr(raw, &stored); err != nil {
			common.SysError(common.LogText("invalid channel reconcile upstream unit rates: %s", err.Error()))
		} else {
			for key, rate := range stored {
				channelId, err := strconv.Atoi(strings.TrimSpace(key))
				if err != nil || channelId <= 0 || !validReconcileUnitRate(rate) {
					continue
				}
				rates[channelId] = rate
			}
		}
	}
	reconcileUnitRateCache.raw = raw
	reconcileUnitRateCache.rates = rates
	return rates
}

// ReconcileUpstreamUnitRate returns the rate an upstream reading must be
// divided by to get USD. A channel without a configured rate uses 1.
func ReconcileUpstreamUnitRate(channelId int) float64 {
	if channelId <= 0 {
		return 1
	}
	if rate, ok := reconcileUpstreamUnitRates()[channelId]; ok {
		return rate
	}
	return 1
}

// GetReconcileUnitRates returns the configured rates with channel names.
func GetReconcileUnitRates() ([]ReconcileUnitRate, error) {
	rates := reconcileUpstreamUnitRates()
	channelIds := make([]int, 0, len(rates))
	for channelId := range rates {
		channelIds = append(channelIds, channelId)
	}
	sort.Ints(channelIds)

	items := make([]ReconcileUnitRate, 0, len(channelIds))
	if len(channelIds) == 0 {
		return items, nil
	}
	channels, err := model.GetChannelsByIds(channelIds)
	if err != nil {
		return nil, err
	}
	names := make(map[int]string, len(channels))
	for _, channel := range channels {
		names[channel.Id] = channel.Name
	}
	for _, channelId := range channelIds {
		items = append(items, ReconcileUnitRate{
			ChannelId:   channelId,
			ChannelName: names[channelId],
			Rate:        rates[channelId],
		})
	}
	return items, nil
}

// GetReconcileUnitRateChannels lists every channel with its upstream address so
// a rate can be applied to all channels sharing one address.
func GetReconcileUnitRateChannels() ([]ReconcileUnitRateChannel, error) {
	channels, err := model.GetChannelUpstreamRefs()
	if err != nil {
		return nil, err
	}
	items := make([]ReconcileUnitRateChannel, 0, len(channels))
	for _, channel := range channels {
		baseURL := ""
		if channel.BaseURL != nil {
			baseURL = strings.TrimSpace(*channel.BaseURL)
		}
		items = append(items, ReconcileUnitRateChannel{
			ChannelId:   channel.Id,
			ChannelName: channel.Name,
			BaseURL:     baseURL,
		})
	}
	return items, nil
}

// SaveReconcileUnitRates replaces the stored rates. Every channel must exist
// and every rate must be a positive number within the supported range.
func SaveReconcileUnitRates(items []ReconcileUnitRate) error {
	stored := make(map[string]float64, len(items))
	channelIds := make([]int, 0, len(items))
	for _, item := range items {
		if item.ChannelId <= 0 {
			return fmt.Errorf("%w: channel_id must be positive", ErrReconcileParameter)
		}
		key := strconv.Itoa(item.ChannelId)
		if _, exists := stored[key]; exists {
			return fmt.Errorf("%w: channel %d is listed twice", ErrReconcileParameter, item.ChannelId)
		}
		if !validReconcileUnitRate(item.Rate) {
			return fmt.Errorf("%w: rate must be greater than 0 and at most %g", ErrReconcileParameter, float64(reconcileUpstreamUnitRateMax))
		}
		stored[key] = item.Rate
		channelIds = append(channelIds, item.ChannelId)
	}

	if len(channelIds) > 0 {
		channels, err := model.GetChannelsByIds(channelIds)
		if err != nil {
			return err
		}
		if len(channels) != len(channelIds) {
			return fmt.Errorf("%w: unknown channel", ErrReconcileParameter)
		}
	}

	value := ""
	if len(stored) > 0 {
		encoded, err := common.Marshal(stored)
		if err != nil {
			return err
		}
		value = string(encoded)
	}
	return model.UpdateOption(reconcileUpstreamUnitRatesOptionKey, value)
}
