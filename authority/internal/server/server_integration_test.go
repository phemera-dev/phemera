//go:build integration

package server

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"

	"connectrpc.com/connect"
	"github.com/The127/go-clock"
	"github.com/The127/go-random"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/config"
	"github.com/phemera-dev/phemera/authority/internal/db"
	"github.com/phemera-dev/phemera/authority/internal/dbtest"
	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/secretengine/postgres"
	"github.com/phemera-dev/phemera/authority/internal/service"
	"github.com/phemera-dev/phemera/authority/internal/store"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
	"github.com/phemera-dev/phemera/gen/phemera/authority/v1/authorityv1connect"
	"github.com/phemera-dev/phemera/internal/certreload"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/secretengine"
)

var _ = Describe("the authority", func() {
	When("a query hangs", func() {
		var authority runningAuthority

		BeforeEach(func(ctx SpecContext) {
			url := dbtest.NewDatabase()
			Expect(MigrateDatabase(ctx, url)).To(Succeed())
			authority = serveAuthority(ctx, url)
			token := signIn(ctx, url)

			// The lock makes the authority's write wait until the spec ends,
			// like a query to a Postgres that doesn't answer.
			holder := dbtest.Connect(ctx, url)
			lockProjects(ctx, holder)

			go createProject(authority.externalAddress, token)

			Eventually(ctx, countSessionsWaitingForALock).WithArguments(holder).Should(Equal(1), "the write never waited for the lock")
		}, NodeTimeout(30*time.Second))

		It("stops", func(ctx SpecContext) {
			authority.stop()

			Eventually(ctx, authority.serveErrorChan).WithTimeout(5*time.Second).Should(Receive(), "the authority didn't stop")
		}, SpecTimeout(30*time.Second))
	})

	When("one of the external API's procedures is called on the internal API's address", func() {
		var authority runningAuthority

		BeforeEach(func(ctx SpecContext) {
			url := dbtest.NewDatabase()
			Expect(MigrateDatabase(ctx, url)).To(Succeed())
			authority = serveAuthority(ctx, url)
		}, NodeTimeout(30*time.Second))

		It("isn't found, over TLS with the internal API's own certificate", func(ctx SpecContext) {
			client := clientTrusting(authority.internalCertFile)
			procedures := []string{
				authorityv1connect.LoginServiceLoginProcedure,
				authorityv1connect.ProjectServiceListProjectsProcedure,
			}

			for _, procedure := range procedures {
				url := "https://" + authority.internalAddress + procedure

				request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader("{}"))
				Expect(err).NotTo(HaveOccurred())
				request.Header.Set("Content-Type", "application/json")

				response, err := client.Do(request)
				Expect(err).NotTo(HaveOccurred())
				Expect(response.Body.Close()).To(Succeed())

				Expect(response.StatusCode).To(Equal(http.StatusNotFound), procedure)
			}
		}, SpecTimeout(30*time.Second))
	})

	When("the database answers", func() {
		var authority runningAuthority

		BeforeEach(func(ctx SpecContext) {
			url := dbtest.NewDatabase()
			Expect(MigrateDatabase(ctx, url)).To(Succeed())
			authority = serveAuthority(ctx, url)
		}, NodeTimeout(30*time.Second))

		It("answers its readiness check with 200 OK", func(ctx SpecContext) {
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+authority.metricsAddress+"/readyz", nil)
			Expect(err).NotTo(HaveOccurred())

			response, err := http.DefaultClient.Do(request)
			Expect(err).NotTo(HaveOccurred())
			Expect(response.Body.Close()).To(Succeed())

			Expect(response.StatusCode).To(Equal(http.StatusOK))
		}, SpecTimeout(30*time.Second))
	})
})

var _ = Describe("run", func() {
	When("a listen address is taken", func() {
		It("fails and tells systemd nothing", func(ctx SpecContext) {
			url := dbtest.NewDatabase()
			Expect(MigrateDatabase(ctx, url)).To(Succeed())

			socket := listenAsSystemd(GinkgoTB())
			taken := listenOnAnyPort(GinkgoTB())

			certFile, keyFile := writeKeyPair(GinkgoTB())
			cfg := config.Config{
				ExternalAPI: config.ExternalAPI{ListenAddress: "127.0.0.1:0", TLS: config.ExternalTLS{Disabled: true}},
				InternalAPI: config.InternalAPI{
					ListenAddress: "127.0.0.1:0",
					TLS:           config.InternalTLS{CertFile: certFile, KeyFile: keyFile},
				},
				Metrics:  config.Metrics{ListenAddress: taken.Addr().String()},
				Database: config.Database{URL: url},
			}

			err := run(ctx, cfg, shutdownTimeout)

			Expect(err).To(MatchError(syscall.EADDRINUSE))
			Expect(socket.SetReadDeadline(time.Now().Add(100 * time.Millisecond))).To(Succeed())
			_, _, err = socket.ReadFrom(make([]byte, 64))
			Expect(err).To(MatchError(os.ErrDeadlineExceeded), "run told systemd something")
		}, SpecTimeout(30*time.Second))
	})
})

var _ = Describe("run", func() {
	When("the secret engine holds values that no asset refers to", func() {
		It("removes the one that is older than an hour, and keeps the new one and the value of an asset", func(ctx SpecContext) {
			url := dbtest.NewDatabase()
			Expect(MigrateDatabase(ctx, url)).To(Succeed())

			pool, err := db.Open(ctx, url)
			Expect(err).NotTo(HaveOccurred())
			DeferCleanup(pool.Close)

			engine := postgres.New(pool)
			referenced := storeSecretBefore(ctx, pool, engine, 2*time.Hour)
			unreferenced := storeSecretBefore(ctx, pool, engine, 2*time.Hour)
			unreferencedAndNew := storeSecretBefore(ctx, pool, engine, 0)
			addSSHAsset(ctx, store.New(pool), referenced)

			certFile, keyFile := writeKeyPair(GinkgoTB())
			cfg := config.Config{
				ExternalAPI: config.ExternalAPI{ListenAddress: "127.0.0.1:0", TLS: config.ExternalTLS{Disabled: true}},
				InternalAPI: config.InternalAPI{
					ListenAddress: "127.0.0.1:0",
					TLS:           config.InternalTLS{CertFile: certFile, KeyFile: keyFile},
				},
				Metrics:  config.Metrics{ListenAddress: "127.0.0.1:0"},
				Database: config.Database{URL: url},
			}

			runCtx, stop := context.WithCancel(ctx)
			runErrorChan := make(chan error, 1)

			go func() {
				runErrorChan <- run(runCtx, cfg, 100*time.Millisecond)
			}()

			Eventually(ctx, func() error {
				_, err := engine.Fetch(ctx, unreferenced)

				return err
			}).Should(MatchError(secretengine.ErrNotFound), "the value that no asset refers to stayed")

			stop()
			Eventually(ctx, runErrorChan).Should(Receive(BeNil()))

			_, err = engine.Fetch(ctx, referenced)
			Expect(err).NotTo(HaveOccurred())
			_, err = engine.Fetch(ctx, unreferencedAndNew)
			Expect(err).NotTo(HaveOccurred())
		}, SpecTimeout(30*time.Second))
	})
})

var _ = Describe("openDatabase", func() {
	When("the authority migrates on start", func() {
		It("creates the table of the Postgres secret engine", func(ctx SpecContext) {
			url := dbtest.NewDatabase()

			pool, err := openDatabase(ctx, config.Database{URL: url, MigrateOnStart: true})

			Expect(err).NotTo(HaveOccurred())
			pool.Close()
			Expect(secretsTableExists(ctx, url)).To(BeTrue())
		})
	})
})

var _ = Describe("MigrateDatabase", func() {
	It("applies the authority's migrations", func(ctx SpecContext) {
		url := dbtest.NewDatabase()

		Expect(MigrateDatabase(ctx, url)).To(Succeed())

		pool, err := db.OpenMigrated(ctx, url)
		Expect(err).NotTo(HaveOccurred())
		pool.Close()
	})

	It("creates the table of the Postgres secret engine", func(ctx SpecContext) {
		url := dbtest.NewDatabase()

		Expect(MigrateDatabase(ctx, url)).To(Succeed())

		Expect(secretsTableExists(ctx, url)).To(BeTrue())
	})
})

func secretsTableExists(ctx context.Context, url string) bool {
	GinkgoHelper()

	var exists bool

	err := dbtest.Connect(ctx, url).QueryRow(ctx, "SELECT to_regclass('secret_engine.secrets') IS NOT NULL").Scan(&exists)
	Expect(err).NotTo(HaveOccurred())

	return exists
}

func storeSecretBefore(ctx context.Context, pool *pgxpool.Pool, engine *postgres.Engine, age time.Duration) secretengine.Reference {
	GinkgoHelper()

	reference, err := engine.Store(ctx, secret.NewBytes([]byte("a stored value")))
	Expect(err).NotTo(HaveOccurred())

	_, err = pool.Exec(ctx,
		"UPDATE secret_engine.secrets SET created_at = now() - $1::interval WHERE id = $2", age, string(reference))
	Expect(err).NotTo(HaveOccurred())

	return reference
}

func addSSHAsset(ctx context.Context, data *store.Store, reference secretengine.Reference) {
	GinkgoHelper()

	projectID, err := model.NewProjectID()
	Expect(err).NotTo(HaveOccurred())
	assetID, err := model.NewAssetID()
	Expect(err).NotTo(HaveOccurred())

	unit := data.NewUnit()
	unit.Projects().Add(&model.Project{ID: projectID, Name: "payments"})
	unit.Assets().Add(&model.Asset{
		ID:        assetID,
		ProjectID: projectID,
		Name:      "bastion",
		Kind:      model.AssetKindSSH,
		SSH: &model.SSHTarget{
			Host:     "bastion.example",
			Port:     22,
			HostKey:  "ssh-ed25519 AAAA",
			UserName: "deploy",
			Secret: model.StoredSSHSecret{
				EngineName: builtInEngineName,
				Reference:  string(reference),
				Kind:       model.SSHSecretKindPassword,
			},
		},
	})
	Expect(unit.Commit(ctx)).To(Succeed())
}

// runningAuthority is an authority that serves in the background.
type runningAuthority struct {
	externalAddress  string
	internalAddress  string
	metricsAddress   string
	internalCertFile string
	stop             context.CancelFunc
	serveErrorChan   chan error
}

// serveAuthority builds the authority's servers on the database at url and
// serves them on listeners that it opens itself. The external API serves
// plain HTTP. It waits only 100 milliseconds for running requests when it
// stops, so the spec doesn't wait the full shutdown timeout.
func serveAuthority(ctx context.Context, url string) runningAuthority {
	GinkgoHelper()

	pool, err := db.Open(ctx, url)
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(pool.Close)

	internalCertFile, internalKeyFile := writeKeyPair(GinkgoTB())
	internalCertificate, err := certreload.Load(internalCertFile, internalKeyFile)
	Expect(err).NotTo(HaveOccurred())

	servers, err := newAuthorityServers(config.Config{}, pool, nil, internalCertificate, http.NotFoundHandler())
	Expect(err).NotTo(HaveOccurred())

	listening := map[string]listeningServer{
		"external-api": {server: servers.externalAPI, listener: listenOnAnyPort(GinkgoTB())},
		"internal-api": {server: servers.internalAPI, listener: listenOnAnyPort(GinkgoTB())},
		"metrics":      {server: servers.metrics, listener: listenOnAnyPort(GinkgoTB())},
	}
	notifier := openNotifier(GinkgoTB())

	serveCtx, stop := context.WithCancel(context.Background())

	authority := runningAuthority{
		externalAddress:  listening["external-api"].listener.Addr().String(),
		internalAddress:  listening["internal-api"].listener.Addr().String(),
		metricsAddress:   listening["metrics"].listener.Addr().String(),
		internalCertFile: internalCertFile,
		stop:             stop,
		serveErrorChan:   make(chan error, 1),
	}

	stopped := make(chan struct{})

	go func() {
		defer close(stopped)

		err := serve(serveCtx, notifier, listening, 100*time.Millisecond)

		// run closes the pool after serve returns.
		pool.Close()

		authority.serveErrorChan <- err
	}()

	DeferCleanup(func() {
		stop()
		Eventually(stopped).WithTimeout(10 * time.Second).Should(BeClosed())
	})

	return authority
}

// lockProjects locks the projects table in a transaction that stays open
// until the connection closes.
func lockProjects(ctx context.Context, conn *pgx.Conn) {
	GinkgoHelper()

	_, err := conn.Exec(ctx, "BEGIN; LOCK TABLE projects IN ACCESS EXCLUSIVE MODE")
	Expect(err).NotTo(HaveOccurred())
}

func countSessionsWaitingForALock(ctx context.Context, conn *pgx.Conn) (int, error) {
	var sessions int

	err := conn.QueryRow(ctx,
		"SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'",
	).Scan(&sessions)

	return sessions, err
}

func clientTrusting(certFile string) *http.Client {
	GinkgoHelper()

	certificate, err := os.ReadFile(certFile) //nolint:gosec // The test wrote the file.
	Expect(err).NotTo(HaveOccurred())

	pool := x509.NewCertPool()
	Expect(pool.AppendCertsFromPEM(certificate)).To(BeTrue())

	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS13}}
	DeferCleanup(transport.CloseIdleConnections)

	return &http.Client{Transport: transport}
}

// createProject sends a write that only ends with the authority. A request
// whose client gives up would cancel its query without the shutdown.
func createProject(address string, token secret.String) {
	client := authorityv1connect.NewProjectServiceClient(http.DefaultClient, "http://"+address)
	request := connect.NewRequest(&authorityv1.CreateProjectRequest{Name: "waits"})
	request.Header().Set("Authorization", "Bearer "+token.Reveal())

	_, _ = client.CreateProject(context.Background(), request)
}

func signIn(ctx context.Context, url string) secret.String {
	GinkgoHelper()

	pool, err := db.Open(ctx, url)
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(pool.Close)

	data := store.New(pool)
	sessions := service.NewSessions(data.Sessions(), data, random.NewCryptoRandom(), clock.NewSystemClock(), time.Hour)

	token, err := sessions.Issue(ctx, storetest.AddUser(ctx, data, "alice"))
	Expect(err).NotTo(HaveOccurred())

	return token
}
