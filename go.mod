module github.com/oboo/moho

go 1.27.3

require (
	github.com/dlclark/regexp2 v1.12.0
	github.com/ebitengine/purego v0.11.1
	github.com/egoist/mygo v1.0.0-beta.11
	github.com/hashicorp/mdns v1.0.6
	github.com/makiuchi-d/gozxing v0.1.1
	github.com/miekg/dns v1.1.55
	github.com/oschwald/maxminddb-golang v1.12.0
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.2
	github.com/tailscale/go-winio v0.0.0-20231025203758-c4f33415bf55
	golang.org/x/image v0.46.0
	golang.org/x/net v0.59.0
	golang.org/x/sys v0.48.0
	golang.org/x/text v0.43.0
	gopkg.in/yaml.v3 v3.0.1
)

require (
	github.com/ProtonMail/go-crypto v1.4.1 // indirect
	github.com/cloudflare/circl v1.6.2 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/klauspost/compress v1.18.6 // indirect
	github.com/ulikunitz/xz v0.5.15 // indirect
	go.digitalxero.dev/rpm v0.3.4 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/mod v0.41.0 // indirect
	golang.org/x/sync v0.24.0 // indirect
	golang.org/x/tools v0.51.0 // indirect
	golang.org/x/xerrors v0.0.0-20200804184101-5ec99f83aff1 // indirect
)

tool github.com/egoist/mygo/cmd/mygo

replace github.com/egoist/mygo => ./third_party/mygo
