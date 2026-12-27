package internal

import (
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"github.com/natholdallas/natools4go/fext"
	"github.com/redis/go-redis/v9"

	"tarot/internal/client"
	"tarot/internal/conf"
	"tarot/internal/db"
	mailer "tarot/internal/mail"
)

// Verification channels, purposes, and lifetime limits.
const (
	VerifyChannelEmail = "email"
	VerifyChannelPhone = "phone"

	VerifyPurposeRegister = "register"
	VerifyPurposeBind     = "bind"
	VerifyPurposeLogin    = "login"

	verifyCodeTTL      = 5 * time.Minute
	verifyCodeCooldown = 60 * time.Second
	verifyMaxAttempts  = 5
)

var phonePattern = regexp.MustCompile(`^\+?[0-9]{6,15}$`)

// redeemCodeScript compares and deletes the code atomically so two concurrent
// requests cannot both redeem the same code.
var redeemCodeScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
  redis.call("DEL", KEYS[1], KEYS[2])
  return 1
end
return 0
`)

// redeemPairScript redeems two codes only when both match, so a registration
// request with both email and phone cannot consume one code while failing on
// the other.
var redeemPairScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] and redis.call("GET", KEYS[2]) == ARGV[2] then
  redis.call("DEL", KEYS[1], KEYS[2], KEYS[3], KEYS[4])
  return 1
end
return 0
`)

// NormalizeTarget validates and normalizes a verification channel target.
// Email is trimmed and lower-cased; phone strips spaces and punctuation.
func NormalizeTarget(channel, raw string) (string, *fext.Fail) {
	switch strings.ToLower(strings.TrimSpace(channel)) {
	case VerifyChannelEmail:
		v := strings.ToLower(strings.TrimSpace(raw))
		if v == "" || len(v) > 256 {
			return "", &fext.Fail{Code: InvalidData}
		}
		addr, err := mail.ParseAddress(v)
		if err != nil || addr.Address != v {
			return "", &fext.Fail{Code: InvalidData}
		}
		return v, nil
	case VerifyChannelPhone:
		v := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(strings.TrimSpace(raw))
		if !phonePattern.MatchString(v) {
			return "", &fext.Fail{Code: InvalidData}
		}
		return v, nil
	default:
		return "", &fext.Fail{Code: InvalidData}
	}
}

// verifyCodeKey namespaces a code by purpose so a registration code cannot be
// replayed for a binding and vice versa.
func verifyCodeKey(purpose, channel, target string) string {
	return "vc:code:" + purpose + ":" + channel + ":" + target
}

func verifyCooldownKey(channel, target string) string {
	return "vc:cooldown:" + channel + ":" + target
}

func verifyAttemptsKey(purpose, channel, target string) string {
	return "vc:attempts:" + purpose + ":" + channel + ":" + target
}

// SendCode generates, stores, and delivers a six-digit verification code for
// an already normalized target. devCode is non-empty only when the code was
// logged instead of sent; callers must expose it only in debug mode.
func SendCode(channel, purpose, target string) (devCode string, fail error) {
	if db.Rx == nil {
		return "", &fext.Fail{Code: OperationFailed, Status: fiber.StatusInternalServerError, System: errors.New("redis unavailable")}
	}
	cooldownKey := verifyCooldownKey(channel, target)
	ok, err := db.Rx.SetNX(db.Rc, cooldownKey, "1", verifyCodeCooldown).Result()
	if err != nil {
		return "", &fext.Fail{Code: OperationFailed, Status: fiber.StatusInternalServerError, System: err}
	}
	if !ok {
		return "", &fext.Fail{Code: TooManyRequests, Status: fiber.StatusTooManyRequests}
	}
	code, codeErr := mailer.GenerateVerificationCode()
	if codeErr != nil {
		if derr := db.Rx.Del(db.Rc, cooldownKey).Err(); derr != nil {
			log.Warn("delete verify cooldown key: ", derr)
		}
		return "", &fext.Fail{Code: OperationFailed, Status: fiber.StatusInternalServerError, System: codeErr}
	}
	codeKey := verifyCodeKey(purpose, channel, target)
	if setErr := db.Rx.Set(db.Rc, codeKey, code, verifyCodeTTL).Err(); setErr != nil {
		if derr := db.Rx.Del(db.Rc, cooldownKey).Err(); derr != nil {
			log.Warn("delete verify cooldown key: ", derr)
		}
		return "", &fext.Fail{Code: OperationFailed, Status: fiber.StatusInternalServerError, System: setErr}
	}
	// A fresh code resets the wrong-attempt counter of the previous one.
	if derr := db.Rx.Del(db.Rc, verifyAttemptsKey(purpose, channel, target)).Err(); derr != nil {
		log.Warn("reset verify attempts key: ", derr)
	}
	devCode, err = deliverCode(channel, target, code)
	if err != nil {
		if derr := db.Rx.Del(db.Rc, codeKey, cooldownKey).Err(); derr != nil {
			log.Warn("delete verify code key: ", derr)
		}
		if fail, ok := err.(*fext.Fail); ok {
			return "", fail
		}
		return "", &fext.Fail{Code: CodeDelivery, Status: fiber.StatusInternalServerError, System: err}
	}
	return devCode, nil
}

// deliverCode sends the code through the configured channel. Email falls back
// to logging in debug mode when SMTP is not configured; production refuses.
func deliverCode(channel, target, code string) (string, error) {
	switch channel {
	case VerifyChannelPhone:
		logged, err := client.SendSMS(target, code)
		if err != nil {
			return "", err
		}
		if logged {
			return code, nil
		}
		return "", nil
	case VerifyChannelEmail:
		if strings.TrimSpace(conf.App.SMTPHost) == "" || strings.TrimSpace(conf.App.SMTPFrom) == "" {
			if conf.App.Debug {
				log.Warn("email verification code (smtp unconfigured, debug): ", target, " ", code)
				return code, nil
			}
			return "", errors.New("smtp not configured")
		}
		m, err := mailer.VerificationCodeTPL("", target, code)
		if err != nil {
			return "", &fext.Fail{Code: OperationFailed, Status: fiber.StatusInternalServerError, System: err}
		}
		if err := mailer.SendMessage(m); err != nil {
			return "", err
		}
		return "", nil
	default:
		return "", errors.New("unknown verification channel")
	}
}

// VerifyCode checks and consumes a verification code. Wrong guesses are
// bounded; the response never reveals whether the code existed.
func VerifyCode(channel, purpose, target, code string) error {
	if db.Rx == nil {
		return &fext.Fail{Code: OperationFailed, Status: fiber.StatusInternalServerError, System: errors.New("redis unavailable")}
	}
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		bumpVerifyAttempts(channel, purpose, target)
		return &fext.Fail{Code: CodeInvalid, Status: fiber.StatusBadRequest}
	}
	codeKey := verifyCodeKey(purpose, channel, target)
	attemptsKey := verifyAttemptsKey(purpose, channel, target)
	redeemed, err := redeemCodeScript.Run(db.Rc, db.Rx, []string{codeKey, attemptsKey}, code).Int()
	if err != nil {
		return &fext.Fail{Code: OperationFailed, Status: fiber.StatusInternalServerError, System: err}
	}
	if redeemed != 1 {
		bumpVerifyAttempts(channel, purpose, target)
		return &fext.Fail{Code: CodeInvalid, Status: fiber.StatusBadRequest}
	}
	return nil
}

// VerifyCodePair checks and consumes two verification codes atomically. Both
// codes must match or neither is consumed; a failed attempt counts against
// both targets.
func VerifyCodePair(
	channelA, purposeA, targetA, codeA string,
	channelB, purposeB, targetB, codeB string,
) error {
	if db.Rx == nil {
		return &fext.Fail{Code: OperationFailed, Status: fiber.StatusInternalServerError, System: errors.New("redis unavailable")}
	}
	codeA = strings.TrimSpace(codeA)
	codeB = strings.TrimSpace(codeB)
	redeemed, err := redeemPairScript.Run(db.Rc, db.Rx, []string{
		verifyCodeKey(purposeA, channelA, targetA),
		verifyCodeKey(purposeB, channelB, targetB),
		verifyAttemptsKey(purposeA, channelA, targetA),
		verifyAttemptsKey(purposeB, channelB, targetB),
	}, codeA, codeB).Int()
	if err != nil {
		return &fext.Fail{Code: OperationFailed, Status: fiber.StatusInternalServerError, System: err}
	}
	if redeemed != 1 {
		bumpVerifyAttempts(channelA, purposeA, targetA)
		bumpVerifyAttempts(channelB, purposeB, targetB)
		return &fext.Fail{Code: CodeInvalid, Status: fiber.StatusBadRequest}
	}
	return nil
}

// bumpVerifyAttempts counts wrong guesses and burns the code after the limit.
func bumpVerifyAttempts(channel, purpose, target string) {
	attemptsKey := verifyAttemptsKey(purpose, channel, target)
	attempts, err := db.Rx.Incr(db.Rc, attemptsKey).Result()
	if err != nil {
		return
	}
	if attempts == 1 {
		if eerr := db.Rx.Expire(db.Rc, attemptsKey, verifyCodeTTL).Err(); eerr != nil {
			log.Warn("expire verify attempts key: ", eerr)
		}
	}
	if attempts >= verifyMaxAttempts {
		if derr := db.Rx.Del(db.Rc, verifyCodeKey(purpose, channel, target), attemptsKey).Err(); derr != nil {
			log.Warn("delete burned verify code key: ", derr)
		}
	}
}
