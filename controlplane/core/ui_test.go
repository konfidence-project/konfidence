package core_test

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"konfidence.cloud/controlplane/core"
	"konfidence.cloud/controlplane/core/internal/webui"
)

const builtIndex = `<!doctype html><html><head><title>Konfidence</title>` +
	`<script type="module" src="/assets/index-4f2a9c1b.js"></script></head>` +
	`<body><div id="root"></div></body></html>`

// builtUI holds what `task web:build` copies into the binary.
func builtUI() fs.FS {
	return fstest.MapFS{
		"dist/.gitkeep":                 {},
		"dist/index.html":               {Data: []byte(builtIndex)},
		"dist/assets/index-4f2a9c1b.js": {Data: []byte(`console.log("konfidence")`)},
		"placeholder/index.html":        {Data: placeholderPage()},
	}
}

// unbuiltUI holds what a binary built without `task web:build` embeds.
func unbuiltUI() fs.FS {
	return fstest.MapFS{
		"dist/.gitkeep":          {},
		"placeholder/index.html": {Data: placeholderPage()},
	}
}

func placeholderPage() []byte {
	page, err := fs.ReadFile(webui.Files(), "placeholder/index.html")
	Expect(err).NotTo(HaveOccurred())
	return page
}

var _ = Describe("the UI on the public port", func() {
	Context("in a binary with a built UI", func() {
		var p *process

		BeforeEach(func() {
			p = startReady(core.NewTestComponent(nil, builtUI()), settings{})
		})

		It("opens the start page in a browser", func() {
			res := p.get("/")

			Expect(res.status).To(Equal(http.StatusOK))
			Expect(res.body).To(Equal(builtIndex))
		})

		It("opens the start page when a browser reloads a deep link", func() {
			res := p.get("/acme/projects")

			Expect(res.status).To(Equal(http.StatusOK))
			Expect(res.body).To(Equal(builtIndex))
		})

		It("answers a missing asset with not found instead of a page", func() {
			res := p.get("/assets/missing.js")

			Expect(res.status).To(Equal(http.StatusNotFound))
			Expect(res.body).NotTo(ContainSubstring(builtIndex))
		})

		It("makes a browser load the start page again, so it gets the UI of a new release", func() {
			res := p.get("/")

			Expect(res.header.Get("Cache-Control")).To(Equal("no-cache"))
		})
	})

	It("starts a binary without a built UI and tells the developer how to build it", func() {
		p := startReady(core.NewTestComponent(nil, unbuiltUI()), settings{})

		res := p.get("/")

		Expect(res.status).To(Equal(http.StatusOK))
		Expect(res.body).To(ContainSubstring("task web:build"))
	})

	Context("with a dev server", func() {
		It("shows the developer the page of the dev server, so a change needs no rebuild", func() {
			vite := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = fmt.Fprintf(w, "vite dev server answers %s", r.URL.RequestURI())
			}))
			DeferCleanup(vite.Close)
			p := startReady(core.NewTestComponent(nil, builtUI()), settings{devServer: vite.URL})

			res := p.get("/src/App.tsx?t=1734430000")

			Expect(res.status).To(Equal(http.StatusOK))
			Expect(res.body).To(Equal("vite dev server answers /src/App.tsx?t=1734430000"))
		})

		It("passes the hot reload of Vite through to the browser", func() {
			vite := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"vite-hmr"}})
				if err != nil {
					return
				}
				defer func() { _ = conn.CloseNow() }()
				_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"type":"connected"}`))
				_, _, _ = conn.Read(r.Context())
			}))
			DeferCleanup(vite.Close)
			p := startReady(core.NewTestComponent(nil, builtUI()), settings{devServer: vite.URL})

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			conn, _, err := websocket.Dial(ctx, "ws://"+p.publicAddress()+"/?token=Zx81kQ", &websocket.DialOptions{
				Subprotocols: []string{"vite-hmr"},
			})
			Expect(err).NotTo(HaveOccurred())
			defer func() { _ = conn.CloseNow() }()
			_, frame, err := conn.Read(ctx)

			Expect(err).NotTo(HaveOccurred())
			Expect(string(frame)).To(Equal(`{"type":"connected"}`))
		})

		It("lets the dev server see a foreign host name, so it can refuse the page of an attacker", func() {
			vite := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = fmt.Fprint(w, r.Host)
			}))
			DeferCleanup(vite.Close)
			p := startReady(core.NewTestComponent(nil, builtUI()), settings{devServer: vite.URL})
			req, err := http.NewRequest(http.MethodGet, p.publicURL()+"/", nil)
			Expect(err).NotTo(HaveOccurred())
			req.Host = "attacker.example"

			resp, err := httpClient().Do(req)

			Expect(err).NotTo(HaveOccurred())
			defer func() { _ = resp.Body.Close() }()
			Expect(io.ReadAll(resp.Body)).To(BeEquivalentTo("attacker.example"))
		})

		It("shows the URL of a stopped dev server", func() {
			stopped := fmt.Sprintf("http://127.0.0.1:%d", freePort())
			p := startReady(core.NewTestComponent(nil, builtUI()), settings{devServer: stopped})

			res := p.get("/")

			Expect(res.status).To(Equal(http.StatusBadGateway))
			Expect(strings.TrimSpace(res.body)).To(ContainSubstring(stopped))
		})
	})
})
