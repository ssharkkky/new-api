package poolmetadata

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApplyOverwritesUntrustedHeadersAndSignsIdentity(t *testing.T) {
	headers := http.Header{}
	headers.Set(HeaderUserID, "attacker")
	headers.Set(HeaderSignature, "forged")
	config := Config{
		Secret:              "0123456789abcdef0123456789abcdef",
		DefaultTrafficClass: "internal", PriceVersion: "prices-2026-07-20",
		TrafficClassByGroup: map[string]string{"vip": "reliable"},
	}
	now := time.Unix(1784500000, 0)
	identity := Identity{RequestID: "req-123", UserID: 42, TokenID: 7, Group: "vip"}
	require.NoError(t, Apply(headers, config, identity, now))
	values := []string{"req-123", "42", "7", "reliable", "prices-2026-07-20", "1784500000"}
	mac := hmac.New(sha256.New, []byte(config.Secret))
	_, _ = mac.Write([]byte(strings.Join(values, "\n")))
	assert.Equal(t, hex.EncodeToString(mac.Sum(nil)), headers.Get(HeaderSignature))
	assert.Equal(t, "42", headers.Get(HeaderUserID))
	assert.Equal(t, "reliable", headers.Get(HeaderTrafficClass))
}

func TestApplyRejectsMissingIdentityAndHeaderInjection(t *testing.T) {
	config := Config{
		Secret:              "0123456789abcdef0123456789abcdef",
		DefaultTrafficClass: "internal", PriceVersion: "v1", TrafficClassByGroup: map[string]string{},
	}
	for _, identity := range []Identity{
		{RequestID: "req", UserID: 0, TokenID: 1},
		{RequestID: "req\nforged", UserID: 1, TokenID: 1},
	} {
		require.Error(t, Apply(http.Header{}, config, identity, time.Now()))
	}
}

func TestConfigFromEnvRequiresStrongSecretAndValidMap(t *testing.T) {
	t.Setenv("POOL_CONNECTOR_METADATA_SECRET", "short")
	_, err := ConfigFromEnv()
	require.Error(t, err)
	t.Setenv("POOL_CONNECTOR_METADATA_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("POOL_CONNECTOR_TRAFFIC_CLASS_MAP", `{"default":"economy","vip":"reliable"}`)
	config, err := ConfigFromEnv()
	require.NoError(t, err)
	assert.Equal(t, "reliable", config.TrafficClassByGroup["vip"])
	assert.Equal(t, "internal", config.DefaultTrafficClass)

	t.Setenv("POOL_CONNECTOR_TRAFFIC_CLASS_MAP", `{" vip ":" reliable "}`)
	config, err = ConfigFromEnv()
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"vip": "reliable"}, config.TrafficClassByGroup)
}
