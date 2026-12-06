package client

import "regexp"

// telegramTokenRE matches a bot credential embedded in a Telegram API URL:
// https://api.telegram.org/bot<id>:<secret>/<method>. Transport errors from
// net/http quote the full request URL, so without redaction the bot token ends
// up in telegram_publish_jobs.last_error, publish_attempts.error_message and the
// journal — i.e. anyone with read access to the database or logs could take over
// the bot.
var telegramTokenRE = regexp.MustCompile(`bot\d+:[A-Za-z0-9_-]{10,}`)

// SanitizeError redacts Telegram bot tokens from an error message before it is
// persisted or logged.
func SanitizeError(msg string) string {
	return telegramTokenRE.ReplaceAllString(msg, "bot***:***")
}
