package poolmetadata

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const (
	HeaderRequestID    = "X-Pool-Request-Id"
	HeaderUserID       = "X-Pool-User-Id"
	HeaderTokenID      = "X-Pool-Token-Id"
	HeaderTrafficClass = "X-Pool-Traffic-Class"
	HeaderPriceVersion = "X-Pool-Price-Version"
	HeaderTimestamp    = "X-Pool-Timestamp"
	HeaderSignature    = "X-Pool-Signature"
)

var safeValue = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:@/-]{0,127}$`)

type Config struct {
	Secret              string
	DefaultTrafficClass string
	TrafficClassByGroup map[string]string
	PriceVersion        string
}

type Identity struct {
	RequestID string
	UserID    int
	TokenID   int
	Group     string
}

func ConfigFromEnv() (Config, error) {
	config := Config{
		Secret:              os.Getenv("POOL_CONNECTOR_METADATA_SECRET"),
		DefaultTrafficClass: strings.TrimSpace(os.Getenv("POOL_CONNECTOR_DEFAULT_TRAFFIC_CLASS")),
		PriceVersion:        strings.TrimSpace(os.Getenv("POOL_CONNECTOR_PRICE_VERSION")),
		TrafficClassByGroup: make(map[string]string),
	}
	if len(config.Secret) < 32 {
		return Config{}, errors.New("POOL_CONNECTOR_METADATA_SECRET must contain at least 32 bytes")
	}
	if config.DefaultTrafficClass == "" {
		config.DefaultTrafficClass = "internal"
	}
	if config.PriceVersion == "" {
		config.PriceVersion = "new-api-v1"
	}
	if err := validateSignedValue("default traffic class", config.DefaultTrafficClass); err != nil {
		return Config{}, err
	}
	if err := validateSignedValue("price version", config.PriceVersion); err != nil {
		return Config{}, err
	}
	rawMap := strings.TrimSpace(os.Getenv("POOL_CONNECTOR_TRAFFIC_CLASS_MAP"))
	if rawMap != "" {
		var parsed map[string]string
		if err := common.UnmarshalJsonStr(rawMap, &parsed); err != nil {
			return Config{}, fmt.Errorf("parse POOL_CONNECTOR_TRAFFIC_CLASS_MAP: %w", err)
		}
		for rawGroup, rawTrafficClass := range parsed {
			group := strings.TrimSpace(rawGroup)
			trafficClass := strings.TrimSpace(rawTrafficClass)
			if err := validateSignedValue("traffic-class group", group); err != nil {
				return Config{}, err
			}
			if err := validateSignedValue("traffic class", trafficClass); err != nil {
				return Config{}, err
			}
			if _, exists := config.TrafficClassByGroup[group]; exists {
				return Config{}, fmt.Errorf("duplicate traffic-class group after trimming: %q", group)
			}
			config.TrafficClassByGroup[group] = trafficClass
		}
	}
	return config, nil
}

func Apply(headers http.Header, config Config, identity Identity, now time.Time) error {
	if headers == nil {
		return errors.New("outbound headers are required")
	}
	if len(config.Secret) < 32 {
		return errors.New("pool metadata secret must contain at least 32 bytes")
	}
	if identity.UserID < 1 || identity.TokenID < 1 {
		return errors.New("positive New API user and token ids are required")
	}
	requestID := strings.TrimSpace(identity.RequestID)
	group := strings.TrimSpace(identity.Group)
	trafficClass := config.DefaultTrafficClass
	if mapped := strings.TrimSpace(config.TrafficClassByGroup[group]); mapped != "" {
		trafficClass = mapped
	}
	for label, value := range map[string]string{
		"request id": requestID, "traffic class": trafficClass, "price version": config.PriceVersion,
	} {
		if err := validateSignedValue(label, value); err != nil {
			return err
		}
	}
	values := []string{
		requestID,
		strconv.Itoa(identity.UserID),
		strconv.Itoa(identity.TokenID),
		trafficClass,
		config.PriceVersion,
		strconv.FormatInt(now.UTC().Unix(), 10),
	}
	removeTrustedHeaders(headers)
	headers.Set(HeaderRequestID, values[0])
	headers.Set(HeaderUserID, values[1])
	headers.Set(HeaderTokenID, values[2])
	headers.Set(HeaderTrafficClass, values[3])
	headers.Set(HeaderPriceVersion, values[4])
	headers.Set(HeaderTimestamp, values[5])
	mac := hmac.New(sha256.New, []byte(config.Secret))
	_, _ = mac.Write([]byte(strings.Join(values, "\n")))
	headers.Set(HeaderSignature, hex.EncodeToString(mac.Sum(nil)))
	return nil
}

func removeTrustedHeaders(headers http.Header) {
	for _, header := range []string{
		HeaderRequestID, HeaderUserID, HeaderTokenID, HeaderTrafficClass,
		HeaderPriceVersion, HeaderTimestamp, HeaderSignature,
	} {
		headers.Del(header)
	}
}

func validateSignedValue(label, value string) error {
	if !safeValue.MatchString(value) {
		return fmt.Errorf("%s contains unsupported characters or length", label)
	}
	return nil
}
