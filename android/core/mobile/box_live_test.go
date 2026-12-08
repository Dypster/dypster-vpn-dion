//go:build live

package mobile

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	sjson "github.com/sagernet/sing/common/json"
)

// go test -tags live,with_gvisor,with_quic,with_utls -run TestBoxLive ./mobile  (ссылки в VLESS_LINK / HY2_LINK)
func TestBoxLive(t *testing.T) {
	for i, env := range []string{"VLESS_LINK", "HY2_LINK"} {
		link := os.Getenv(env)
		if link == "" {
			t.Skip("нет " + env)
		}
		p, err := ImportProfile(link)
		if err != nil {
			t.Fatalf("%s import: %v", env, err)
		}
		var prof map[string]any
		_ = json.Unmarshal([]byte(p), &prof)
		out, _ := boxOutbound(link)
		port := 18990 + i
		cfg, _ := json.Marshal(map[string]any{
			"log":       map[string]any{"level": "warn"},
			"inbounds":  []any{map[string]any{"type": "mixed", "listen": "127.0.0.1", "listen_port": port}},
			"outbounds": []any{out},
		})
		ctx := box.Context(context.Background(), include.InboundRegistry(), include.OutboundRegistry(), include.EndpointRegistry(),
			include.DNSTransportRegistry(), include.ServiceRegistry(), include.CertificateProviderRegistry())
		opts, err := sjson.UnmarshalExtendedContext[option.Options](ctx, cfg)
		if err != nil {
			t.Fatalf("%s options: %v", env, err)
		}
		b, err := box.New(box.Options{Context: ctx, Options: opts})
		if err != nil {
			t.Fatalf("%s new: %v", env, err)
		}
		if err = b.Start(); err != nil {
			t.Fatalf("%s start: %v", env, err)
		}
		proxy, _ := url.Parse("socks5://127.0.0.1:" + itoa(port))
		cl := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}}
		start := time.Now()
		resp, err := cl.Get("https://api.ipify.org")
		if err != nil {
			b.Close()
			t.Fatalf("%s (%v) GET: %v", env, prof["mode"], err)
		}
		ip, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		t.Logf("%s mode=%v name=%v → exit IP %s за %v", env, prof["mode"], prof["name"], ip, time.Since(start).Round(time.Millisecond))
		b.Close()
	}
	conf, err := boxConfig(os.Getenv("VLESS_LINK"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := box.Context(context.Background(), include.InboundRegistry(), include.OutboundRegistry(), include.EndpointRegistry(),
		include.DNSTransportRegistry(), include.ServiceRegistry(), include.CertificateProviderRegistry())
	if _, err := sjson.UnmarshalExtendedContext[option.Options](ctx, []byte(conf)); err != nil {
		t.Fatalf("полный конфиг не разбирается: %v", err)
	}
	t.Log("полный конфиг (tun) разбирается")
}

func itoa(n int) string { return string(rune('0'+n/10000%10)) + string(rune('0'+n/1000%10)) + string(rune('0'+n/100%10)) + string(rune('0'+n/10%10)) + string(rune('0'+n%10)) }
