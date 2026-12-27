// Package mail to send email
package mail

import "github.com/gofiber/fiber/v3/log"

// SendMail dials the configured SMTP server and delivers the message in one
// shot, closing the connection afterwards.
func SendMail(to []string, subject string, build func(*Message)) error {
	m := NewMessage(to, subject)
	build(m)
	return SendMessage(m)
}

// SendMessage dials the configured SMTP server and delivers an already built
// message in one shot, closing the connection afterwards.
func SendMessage(m *Message) error {
	cl, err := NewClient()
	if err != nil {
		return err
	}
	defer func() {
		if cerr := cl.Close(); cerr != nil {
			log.Warn("close smtp client: ", cerr)
		}
	}()
	return cl.Send(m)
}
