# Pool Connector trusted metadata

This public AGPL fork adds an opt-in channel setting named
`pool_trusted_metadata`. It is intended only for a self-hosted Pool Connector
channel. Existing official and third-party channels retain their original
request behavior unless an administrator explicitly enables the setting.

## Security boundary

New API is the trusted source for the authenticated user, token, group, and
request ID. When the setting is enabled, New API applies trusted metadata only
after provider headers and channel header overrides have been resolved. Any
client-supplied or channel-configured values for these headers are replaced:

- `X-Pool-Request-Id`
- `X-Pool-User-Id`
- `X-Pool-Token-Id`
- `X-Pool-Traffic-Class`
- `X-Pool-Price-Version`
- `X-Pool-Timestamp`
- `X-Pool-Signature`

If the secret or authenticated identity is missing or invalid, the request is
rejected before it is sent to the Pool Connector. HTTP, multipart/form, and
WebSocket relay paths use the same rule.

## Configuration

Set these environment variables on every New API instance:

```dotenv
POOL_CONNECTOR_METADATA_SECRET=replace-with-at-least-32-random-bytes
POOL_CONNECTOR_DEFAULT_TRAFFIC_CLASS=internal
POOL_CONNECTOR_TRAFFIC_CLASS_MAP={"default":"economy","vip":"reliable"}
POOL_CONNECTOR_PRICE_VERSION=prices-2026-07-20
```

Set the matching secret on every Pool Connector instance:

```dotenv
CONNECTOR_TRUSTED_METADATA_SECRET=replace-with-at-least-32-random-bytes
```

The traffic-class map is a JSON object from New API group name to Connector
traffic class. Group names and values are trimmed and validated during request
signing. An unmapped group uses `POOL_CONNECTOR_DEFAULT_TRAFFIC_CLASS`.

`POOL_CONNECTOR_PRICE_VERSION` is an immutable label, not a price value. Change
it whenever the price table changes so usage and settlement records remain
reproducible.

## Signature contract

The HMAC payload is the following six UTF-8 strings joined with a single line
feed (`\n`) and no trailing line feed:

```text
request_id
user_id
token_id
traffic_class
price_version
unix_timestamp
```

New API computes HMAC-SHA256 with `POOL_CONNECTOR_METADATA_SECRET` and writes
the lowercase hexadecimal result to `X-Pool-Signature`. The Connector verifies
the signature with constant-time comparison and rejects timestamps outside its
configured clock-skew window. Keep New API and Connector hosts synchronized by
NTP.

## Enabling a channel

1. Create a custom/OpenAI-compatible channel whose base URL is the internal
   Pool Connector HTTP endpoint.
2. Use the Connector's dedicated public channel key as that channel's API key.
3. Configure only the models and New API groups permitted to use the pool.
4. Open advanced channel settings and enable **Pool Connector Trusted
   Metadata**.
5. Send a test request and confirm the Connector accepts the signature.

Do not enable this option for an official provider endpoint: these identity
headers are internal control-plane data and should not leave your network.

## Secret rotation

The current protocol has one active metadata secret. Rotate it as a coordinated
operation: stop or drain Pool-channel traffic, deploy the same new random
secret to all Connector and New API instances, restart them, verify a signed
test request, then resume traffic. Never reuse this secret as a New API session,
provider, enrollment, or node-token secret.

## License and source publication

This integration modifies New API and is distributed under the repository's
GNU Affero General Public License. If you provide the modified service over a
network, preserve the license and notices and offer the corresponding source
for the deployed New API version. Proprietary Pool Connector and Pool Agent
components should remain separate processes connected through documented HTTP
and gRPC protocols; this document is technical guidance, not legal advice.
