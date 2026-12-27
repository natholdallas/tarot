package client

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // Aliyun RPC signature v1 requires HMAC-SHA1
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3/log"
	"github.com/google/uuid"

	"tarot/internal/conf"
)

// SMS providers accepted by sms.provider.
const (
	SMSProviderLog    = "log"
	SMSProviderAliyun = "aliyun"
)

// SendSMS delivers a verification code to phone. logged reports that the code
// was written to the server log instead of being sent (provider "log"), so the
// caller may surface it as a dev code in debug mode.
func SendSMS(phone, code string) (logged bool, err error) {
	provider := conf.App.SMSProvider
	if provider == "" {
		provider = SMSProviderLog
	}
	switch provider {
	case SMSProviderLog:
		if !conf.App.Debug {
			return false, errors.New(`sms provider "log" is only allowed in debug mode`)
		}
		log.Warn("sms verification code (provider=log): ", phone, " ", code)
		return true, nil
	case SMSProviderAliyun:
		return false, sendAliyunSMS(phone, code)
	default:
		return false, fmt.Errorf("unknown sms provider %q", provider)
	}
}

// aliyunSMSResponse is the Dysmsapi SendSms response body.
type aliyunSMSResponse struct {
	Code      string `json:"Code"`
	Message   string `json:"Message"`
	BizID     string `json:"BizId"`
	RequestID string `json:"RequestId"`
}

// sendAliyunSMS calls the Aliyun Dysmsapi SendSms action using the RPC
// signature method (HMAC-SHA1, SignatureVersion 1.0).
func sendAliyunSMS(phone, code string) error {
	if conf.App.SMSAccessKeyID == "" || conf.App.SMSAccessKeySecret == "" ||
		conf.App.SMSSignName == "" || conf.App.SMSTemplateCode == "" {
		return errors.New("aliyun sms not configured")
	}
	templateParam, err := json.Marshal(map[string]string{"code": code})
	if err != nil {
		return err
	}
	endpoint := conf.App.SMSEndpoint
	if endpoint == "" {
		endpoint = "https://dysmsapi.aliyuncs.com"
	}
	params := map[string]string{
		"AccessKeyId":      conf.App.SMSAccessKeyID,
		"Action":           "SendSms",
		"Format":           "JSON",
		"PhoneNumbers":     phone,
		"SignName":         conf.App.SMSSignName,
		"SignatureMethod":  "HMAC-SHA1",
		"SignatureNonce":   uuid.NewString(),
		"SignatureVersion": "1.0",
		"TemplateCode":     conf.App.SMSTemplateCode,
		"TemplateParam":    string(templateParam),
		"Timestamp":        time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		"Version":          "2017-05-25",
	}
	params["Signature"] = aliyunSignature(params, conf.App.SMSAccessKeySecret)

	resp := aliyunSMSResponse{}
	r, err := requestClient().R().
		SetFormData(params).
		SetResult(&resp).
		Post(endpoint)
	if err != nil {
		return err
	}
	if r.IsStatusFailure() {
		return fmt.Errorf("aliyun sms error: status %d", r.StatusCode())
	}
	if resp.Code != "OK" {
		return fmt.Errorf("aliyun sms error: %s: %s", resp.Code, resp.Message)
	}
	return nil
}

// aliyunSignature builds the RPC v1 signature over the sorted, RFC 3986
// percent-encoded parameters. The Signature key must not be present already.
func aliyunSignature(params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, aliyunPercentEncode(k)+"="+aliyunPercentEncode(params[k]))
	}
	stringToSign := "POST&%2F&" + aliyunPercentEncode(strings.Join(pairs, "&"))
	mac := hmac.New(sha1.New, []byte(secret+"&"))
	mac.Write([]byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// aliyunPercentEncode encodes per RFC 3986: everything except unreserved
// characters (A-Z a-z 0-9 - _ . ~) becomes %XX with uppercase hex.
func aliyunPercentEncode(s string) string {
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}
