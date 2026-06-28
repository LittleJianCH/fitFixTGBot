// FIT Fix Telegram Bot — receives FIT files, corrects GCJ-02 → WGS-84
// coordinates, and returns the fixed file.
//
// Usage: set TG_BOT_TOKEN environment variable and run.
package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"

	"fitfixtgbot/gcjfix"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func main() {
	token := os.Getenv("TG_BOT_TOKEN")
	if token == "" {
		log.Fatal("TG_BOT_TOKEN environment variable is required")
	}

	bot, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		log.Fatalf("failed to create bot: %v", err)
	}

	bot.Debug = false
	log.Printf("Bot authorised as %s", bot.Self.UserName)

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := bot.GetUpdatesChan(u)
	for update := range updates {
		if update.Message == nil {
			continue
		}

		chatID := update.Message.Chat.ID

		// /start command
		if update.Message.IsCommand() && update.Message.Command() == "start" {
			msg := tgbotapi.NewMessage(chatID,
				"👋 欢迎使用 FIT 坐标系修复机器人！\n\n"+
					"直接发送 .fit 文件给我，我会将记录中的 GCJ-02 (火星坐标系) 坐标"+
					"纠偏为 WGS-84 坐标系，方便上传 Strava。\n\n"+
					"所有功率、心率、海拔、时间等数据原样保留。")
			if _, err := bot.Send(msg); err != nil {
				log.Printf("send start message error: %v", err)
			}
			continue
		}

		// Document (FIT file) handling
		if update.Message.Document != nil {
			handleDocument(bot, update)
			continue
		}

		// Unsupported message
		msg := tgbotapi.NewMessage(chatID, "请直接发送 .fit 文件给我。")
		if _, err := bot.Send(msg); err != nil {
			log.Printf("send help message error: %v", err)
		}
	}
}

func handleDocument(bot *tgbotapi.BotAPI, update tgbotapi.Update) {
	chatID := update.Message.Chat.ID
	doc := update.Message.Document

	// Validate file extension
	fileName := doc.FileName
	if !strings.HasSuffix(strings.ToLower(fileName), ".fit") {
		msg := tgbotapi.NewMessage(chatID, "⚠️ 请发送 .fit 格式的文件。")
		msg.ReplyToMessageID = update.Message.MessageID
		bot.Send(msg)
		return
	}

	// Notify user we're processing
	statusMsg := tgbotapi.NewMessage(chatID, "⏳ 正在处理 FIT 文件...")
	statusMsg.ReplyToMessageID = update.Message.MessageID
	sent, _ := bot.Send(statusMsg)

	// Download file from Telegram
	fileData, err := downloadFile(bot, doc.FileID)
	if err != nil {
		editMsg := tgbotapi.NewEditMessageText(chatID, sent.MessageID,
			fmt.Sprintf("❌ 下载文件失败: %v", err))
		bot.Send(editMsg)
		return
	}

	// Fix the FIT file
	fixedData, count, err := gcjfix.FixFitFile(fileData)
	if err != nil {
		editMsg := tgbotapi.NewEditMessageText(chatID, sent.MessageID,
			fmt.Sprintf("❌ 处理文件失败: %v", err))
		bot.Send(editMsg)
		return
	}

	if count == 0 {
		editMsg := tgbotapi.NewEditMessageText(chatID, sent.MessageID,
			"⚠️ 文件中未找到坐标数据，可能不含 GPS 记录。")
		bot.Send(editMsg)
		return
	}

	// Build output filename: a.fit → a_fix.fit
	baseName := strings.TrimSuffix(fileName, ".fit")
	baseName = strings.TrimSuffix(baseName, ".FIT") // handle uppercase
	outputName := baseName + "_fix.fit"

	// Send fixed file as reply
	docMsg := tgbotapi.NewDocument(chatID, tgbotapi.FileBytes{
		Name:  outputName,
		Bytes: fixedData,
	})
	docMsg.ReplyToMessageID = update.Message.MessageID

	if _, err := bot.Send(docMsg); err != nil {
		log.Printf("send document error: %v", err)
		editMsg := tgbotapi.NewEditMessageText(chatID, sent.MessageID,
			fmt.Sprintf("❌ 发送文件失败: %v", err))
		bot.Send(editMsg)
		return
	}

	// Update status message
	editMsg := tgbotapi.NewEditMessageText(chatID, sent.MessageID,
		fmt.Sprintf("✅ 已修复 %d 个坐标点 (GCJ-02 → WGS-84)，输出: %s", count, outputName))
	bot.Send(editMsg)
}

// downloadFile downloads a file from Telegram by file ID.
func downloadFile(bot *tgbotapi.BotAPI, fileID string) ([]byte, error) {
	file, err := bot.GetFile(tgbotapi.FileConfig{FileID: fileID})
	if err != nil {
		return nil, fmt.Errorf("get file info: %w", err)
	}

	// Build download URL
	url := fmt.Sprintf("https://api.telegram.org/file/bot%s/%s",
		bot.Token, file.FilePath)

	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download returned status %d", resp.StatusCode)
	}

	return io.ReadAll(resp.Body)
}
