package system_setting

var ServerAddress = "https://songsongai.com"
var TaskPublicAddress = ""
var WorkerUrl = ""
var WorkerValidKey = ""
var WorkerAllowHttpImageRequestEnabled = false
var TelegramNotifyBotName = ""
var TelegramNotifyBotToken = ""

func EnableWorker() bool {
	return WorkerUrl != ""
}
