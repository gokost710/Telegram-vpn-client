package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"golang.org/x/crypto/ssh"
)

const TGAPIKEY = "8287944294:AAFmh_84FsvnniYROprYyZzyQgwaEP5spr0"
const SERVADDRES = "130.49.178.165"
const PASSWORD = "UHDfoNR79dOdRI"
const SCRIPTPATH = "/root/openvpn-install.sh"

func main() {

	bot, err := tgbotapi.NewBotAPI(TGAPIKEY)
	if err != nil {
		log.Panic(err)
	}

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := bot.GetUpdatesChan(u)

	for update := range updates {
		chatID := update.Message.Chat.ID

		if update.Message.IsCommand() && update.Message.Command() == "start" {
			keyboard := tgbotapi.NewReplyKeyboard(
				tgbotapi.NewKeyboardButtonRow(
					tgbotapi.NewKeyboardButton("🚀 Запустить скрипт"),
				),
			)

			keyboard.ResizeKeyboard = true
			keyboard.OneTimeKeyboard = true

			msg := tgbotapi.NewMessage(chatID, "Выберите действие:")
			msg.ReplyMarkup = keyboard
			bot.Send(msg)
		}

		if update.Message != nil && update.Message.Text == "🚀 Запустить скрипт" {
			filePath := getFileOnServer()
			fileName := filePath[6:]

			client, session, err := getSession()
			if err != nil {
				log.Printf("Ошибка создания сессии: %v", err)
				msg := tgbotapi.NewMessage(chatID, "Ошибка подключения к серверу")
				bot.Send(msg)
				continue
			}
			defer client.Close()
			defer session.Close()

			stdout, err := session.StdoutPipe()
			if err != nil {
				log.Printf("Ошибка получения stdout: %v", err)
				continue
			}

			if err := session.Start(fmt.Sprintf("cat %s", filePath)); err != nil {
				log.Printf("Ошибка запуска команды: %v", err)
				continue
			}

			file, err := os.Create(fileName)
			if err != nil {
				log.Printf("Ошибка создания файла: %v", err)
				continue
			}

			_, err = io.Copy(file, stdout)
			if err != nil {
				log.Printf("Ошибка копирования: %v", err)
			}

			if err := session.Wait(); err != nil {
				log.Printf("Команда завершилась с ошибкой: %v", err)
			}

			fileMsg := tgbotapi.NewDocument(chatID, tgbotapi.FilePath("./"+fileName))
			fileMsg.Caption = "Ваш VPN конфиг"
			bot.Send(fileMsg)

			file.Close()

			err = os.Remove("./" + fileName)
			if err != nil {
				fmt.Println(err)
			}

			_, newSession, err := getSession()
			if err != nil {
				fmt.Println(err)

			}

			err = newSession.Run("rm " + fileName)
			if err != nil {
				fmt.Println(err)
			}
		}
	}
}

func getSession() (*ssh.Client, *ssh.Session, error) {
	client, err := ssh.Dial("tcp", SERVADDRES+":22", &ssh.ClientConfig{
		User: "root",
		Auth: []ssh.AuthMethod{
			ssh.Password(PASSWORD),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})

	if err != nil {
		return nil, nil, fmt.Errorf("failed to connect to server: %v", err)
	}

	session, err := client.NewSession()
	if err != nil {
		client.Close()
		return nil, nil, fmt.Errorf("failed to create session: %v", err)
	}

	return client, session, nil
}

func getFileOnServer() string {
	client, session, err := getSession()
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	defer session.Close()

	stdin, err := session.StdinPipe()
	if err != nil {
		log.Fatal(err)
	}

	var stdoutBuf, stderrBuf bytes.Buffer
	session.Stdout = &stdoutBuf
	session.Stderr = &stderrBuf

	if err := session.Start(SCRIPTPATH); err != nil {
		log.Fatal(err)
	}

	io.WriteString(stdin, "1\n")

	timestamp := time.Now().UnixNano()
	hash := sha256.Sum256([]byte(fmt.Sprintf("%d", timestamp)))
	fileName := fmt.Sprintf("%x", hash[:8])

	io.WriteString(stdin, fileName+"\n")

	stdin.Close()

	err = session.Wait()
	if err != nil {
		if exitErr, ok := err.(*ssh.ExitError); ok {
			fmt.Printf("Скрипт завершился с кодом: %d\n", exitErr.ExitStatus())
		} else {
			log.Printf("Ошибка: %v", err)
		}
	}

	return "/root/" + fileName + ".ovpn"
}
