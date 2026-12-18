package broker_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"sync"
	"time"

	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/metric/noop"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	jobsv1 "konfidence.cloud/api/konfidence/internalapi/jobs/v1"
	"konfidence.cloud/api/konfidence/internalapi/jobs/v1/jobsv1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/broker"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/internal/jobs"
	"konfidence.cloud/internal/jobs/jobstest"
	"konfidence.cloud/internal/runtime"
)

var _ = Describe("The job broker of the core", func() {
	// The shared rows of jobs spec section 15 hold the broker to the same
	// outcomes as the fake job queue that component tests use.
	jobstest.Run(newBrokerDriver)

	// The broker rows run only here: they need replicas, the database,
	// transactions, schedules, and expired leases.
	It("does not restart a running build when the core is deployed", func() {
		pool := openPool(migratedDatabase())
		old := startReplica(pool)
		next := startReplica(pool)
		id := enqueue(pool, old.broker, buildRelease.Job(wrapperspb.String("bld-checkout-api-1.4.2")))
		lease := claimOne(old.jobs("builder"), buildRelease.Queue(), buildRelease.Name())

		old.stop()
		_, err := next.jobs("builder").Complete(context.Background(), ack(lease))

		Expect(err).NotTo(HaveOccurred())
		Expect(get(pool, next.broker, id)).To(SatisfyAll(
			HaveField("State", "completed"),
			HaveField("Attempt", 1),
			HaveField("Errors", BeEmpty()),
		))
	})

	It("does not restart running builds when database maintenance takes longer than a lease", func() {
		url := migratedDatabase()
		proxy, proxied := startProxy(url)
		direct := openPool(url)
		replica := startReplica(openPool(proxied))
		builder := replica.jobs("builder")
		id := enqueue(direct, replica.broker, buildRelease.Job(wrapperspb.String("bld-checkout-api-1.4.2")))
		lease := claimOne(builder, buildRelease.Queue(), buildRelease.Name())

		proxy.cut()
		// The outage itself is the input: it lasts longer than one lease of 2 s.
		time.Sleep(3 * time.Second)
		proxy.restore()

		// The replica hands out another build once it reaches the database again.
		enqueue(direct, replica.broker, buildRelease.Job(wrapperspb.String("bld-checkout-api-1.4.3")))
		Eventually(func(g Gomega) {
			resp, err := builder.Claim(context.Background(), &jobsv1.ClaimRequest{
				Queue: buildRelease.Queue().Name, Kinds: []string{buildRelease.Name()}, Capacity: 1,
			})
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(resp.GetLeases()).To(HaveLen(1))
		}).WithTimeout(5 * time.Second).WithPolling(100 * time.Millisecond).Should(Succeed())

		// The builder of the first build heartbeats only after the replica has
		// swept several times since it reached the database again, as a
		// subscriber whose heartbeats failed during the outage does.
		time.Sleep(800 * time.Millisecond)
		heartbeat, err := builder.Heartbeat(context.Background(), &jobsv1.HeartbeatRequest{Leases: []*jobsv1.LeaseRef{lease.GetRef()}})
		Expect(err).NotTo(HaveOccurred())
		Expect(heartbeat.GetLost()).To(BeEmpty())

		_, err = builder.Complete(context.Background(), ack(lease))
		Expect(err).NotTo(HaveOccurred())
		Expect(get(direct, replica.broker, id)).To(SatisfyAll(
			HaveField("State", "completed"),
			HaveField("Attempt", 1),
			HaveField("Errors", BeEmpty()),
		))
	})

	It("starts no build when the creation of its release fails", func() {
		pool := openPool(migratedDatabase())
		replica := startReplica(pool)
		errReleaseFailed := errors.New("the release checkout-api 1.4.2 already exists")

		var ids []uuid.UUID
		err := pool.InTx(context.Background(), db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
			enqueued, err := replica.broker.Enqueue(ctx, tx, buildRelease.Job(wrapperspb.String("bld-checkout-api-1.4.2")))
			if err != nil {
				return err
			}
			ids = enqueued
			return errReleaseFailed
		})

		Expect(err).To(MatchError(errReleaseFailed))
		Expect(ids).To(HaveLen(1))
		Expect(claim(replica.jobs("builder"), buildRelease.Queue(), 10, buildRelease.Name())).To(BeEmpty())
		_, err = replica.broker.Get(context.Background(), pool, ids[0])
		Expect(err).To(MatchError(broker.ErrNotFound))
	})

	It("starts one repository sweep per period when three core replicas run", func() {
		pool := openPool(migratedDatabase())
		schedule := broker.WithSchedules(jobs.Every(time.Second, sweepRepositories.Job(&emptypb.Empty{})))
		first := startReplica(pool, schedule)
		startReplica(pool, schedule)
		startReplica(pool, schedule)
		scanner := first.jobs("scanner")

		// The scanner finishes each sweep at once, so no waiting sweep holds
		// back the sweep of another replica. The elapsed periods are the input.
		sweepsPerPeriod := map[int64]int{}
		end := time.Now().Add(3*time.Second + 500*time.Millisecond)
		for time.Now().Before(end) {
			for _, l := range claim(scanner, sweepRepositories.Queue(), 10, sweepRepositories.Name()) {
				job := get(pool, first.broker, uuid.MustParse(l.GetRef().GetJobId()))
				sweepsPerPeriod[job.PeriodStart.Unix()]++
				_, err := scanner.Complete(context.Background(), ack(l))
				Expect(err).NotTo(HaveOccurred())
			}
		}

		Expect(len(sweepsPerPeriod)).To(BeNumerically(">=", 3), "a sweep starts in every period")
		Expect(sweepsPerPeriod).To(HaveEach(1), "no period starts a second sweep")
	})

	It("does not pile up repository sweeps while the scanner is stopped", func() {
		pool := openPool(migratedDatabase())
		replica := startReplica(pool, broker.WithSchedules(jobs.Every(time.Second, sweepRepositories.Job(&emptypb.Empty{}))))

		// The elapsed periods are the input: three periods pass without a scanner.
		time.Sleep(3*time.Second + 200*time.Millisecond)

		Expect(claim(replica.jobs("scanner"), sweepRepositories.Queue(), 10, sweepRepositories.Name())).To(HaveLen(1))
	})

	It("keeps a cut-off builder from overwriting the result of a newer build attempt", func() {
		pool := openPool(migratedDatabase())
		replica := startReplica(pool)
		builder := replica.jobs("builder")
		id := enqueue(pool, replica.broker, buildRelease.Job(wrapperspb.String("bld-checkout-api-1.4.2")))
		cutOff := claimOne(builder, buildRelease.Queue(), buildRelease.Name())

		// The cut-off builder sends no heartbeat, so its lease expires and
		// another builder leases the job again.
		Eventually(claim).WithArguments(builder, buildRelease.Queue(), uint32(1), buildRelease.Name()).
			WithTimeout(8 * time.Second).WithPolling(100 * time.Millisecond).Should(HaveLen(1))

		_, err := builder.Complete(context.Background(), ack(cutOff))

		Expect(connect.CodeOf(err)).To(Equal(connect.CodeAborted))
		Expect(get(pool, replica.broker, id)).To(SatisfyAll(
			HaveField("State", "leased"),
			HaveField("Attempt", 2),
		))
	})
})

// The kinds of the broker rows. jobstest declares its own kinds for the shared
// rows; these only need a queue that a builder and a scanner own.
var (
	buildRelease = jobs.NewKind[*wrapperspb.StringValue](queueOf("builder")).
			Timeout(time.Minute).
			Attempts(10).
			Priority(jobs.PriorityNormal).
			Right("release.create")
	sweepRepositories = jobs.NewKind[*emptypb.Empty](queueOf("scanner")).
				Timeout(30 * time.Second).
				Attempts(3).
				Priority(jobs.PriorityBackground).
				Right("installation.operate")
)

func queueOf(owner string) jobs.Queue {
	for _, q := range jobstest.Queues() {
		if q.Owner == owner {
			return q
		}
	}
	panic("jobstest declares no queue of " + owner)
}

// rowConfig shortens the waits of D-253 as jobstest does, so no row waits
// longer than 10 s. The claim recheck also paces the schedules (jobs §6.1).
func rowConfig() broker.Config {
	cfg := broker.DefaultConfig()
	cfg.LeaseTime = 2 * time.Second
	cfg.ClaimWait = 100 * time.Millisecond
	cfg.ClaimRecheck = 100 * time.Millisecond
	cfg.Sweep = 200 * time.Millisecond
	return cfg
}

func noBackoff(int) time.Duration { return 0 }

// replica is one core replica: a broker, and the internal port that serves
// its JobService the way the core does.
type replica struct {
	broker *broker.Broker
	server *connect.Server
	stop   func()
}

func startReplica(pool *db.Pool, opts ...broker.Option) *replica {
	return startReplicaWith(pool, rowConfig(), append([]broker.Option{
		broker.WithQueues(jobstest.Queues()...),
		broker.WithBackoff(noBackoff),
	}, opts...)...)
}

// startReplicaWith runs the broker until the spec ends. stop ends it earlier,
// as a deploy ends a replica: its server takes no further call.
func startReplicaWith(pool *db.Pool, cfg broker.Config, opts ...broker.Option) *replica {
	b, err := broker.New(pool, slog.New(slog.NewTextHandler(GinkgoWriter, nil)), cfg, opts...)
	Expect(err).NotTo(HaveOccurred())

	server := connect.NewServer()
	for _, m := range access.Methods(func(s *connect.Server) { jobsv1connect.RegisterJobServiceHandler(s, b.Handler()) }) {
		m.Handler = access.Internal(b.Lease(m.Handler))
		server.Register(m)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = b.Run(ctx)
	}()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			<-done
		})
	}
	DeferCleanup(stop)
	return &replica{broker: b, server: server, stop: stop}
}

// client calls the internal port of the replica as the runtime does for a
// component: in process, named as the caller, with the lease of its context.
func (r *replica) client(component string) *connect.Client {
	return connect.NewClient(connectinprocess.New(r.server), runtime.CallAs(component), runtime.SendLease)
}

func (r *replica) jobs(component string) jobsv1connect.JobServiceClient {
	return jobsv1connect.NewJobServiceClient(r.client(component))
}

func enqueue(pool *db.Pool, b *broker.Broker, d jobs.Draft) uuid.UUID {
	var ids []uuid.UUID
	err := pool.InTx(context.Background(), db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		var err error
		ids, err = b.Enqueue(ctx, tx, d)
		return err
	})
	Expect(err).NotTo(HaveOccurred())
	Expect(ids).To(HaveLen(1))
	return ids[0]
}

func get(pool *db.Pool, b *broker.Broker, id uuid.UUID) broker.Job {
	job, err := b.Get(context.Background(), pool, id)
	Expect(err).NotTo(HaveOccurred())
	return job
}

func claim(c jobsv1connect.JobServiceClient, q jobs.Queue, capacity uint32, kinds ...string) []*jobsv1.Lease {
	resp, err := c.Claim(context.Background(), &jobsv1.ClaimRequest{Queue: q.Name, Kinds: kinds, Capacity: capacity})
	Expect(err).NotTo(HaveOccurred())
	return resp.GetLeases()
}

func claimOne(c jobsv1connect.JobServiceClient, q jobs.Queue, kind string) *jobsv1.Lease {
	leases := claim(c, q, 1, kind)
	Expect(leases).To(HaveLen(1))
	return leases[0]
}

func ack(l *jobsv1.Lease) *jobsv1.CompleteRequest {
	return &jobsv1.CompleteRequest{Lease: l.GetRef(), Outcome: &jobsv1.CompleteRequest_Ack{Ack: &jobsv1.Ack{}}}
}

// brokerDriver runs the shared rows against one replica on its own database.
type brokerDriver struct {
	pool    *db.Pool
	replica *replica
}

// newBrokerDriver passes every value of cfg on as it is. jobstest has no claim
// recheck, so the driver keeps the short one of rowConfig.
func newBrokerDriver(cfg jobstest.Config) jobstest.Driver {
	pool := openPool(migratedDatabase())
	bc := rowConfig()
	bc.LeaseTime = cfg.LeaseTime
	bc.ClaimWait = cfg.ClaimWait
	bc.Sweep = cfg.Sweep
	r := startReplicaWith(pool, bc, broker.WithQueues(cfg.Queues...), broker.WithBackoff(cfg.Backoff))
	return &brokerDriver{pool: pool, replica: r}
}

func (d *brokerDriver) Enqueue(draft jobs.Draft) string {
	return enqueue(d.pool, d.replica.broker, draft).String()
}

func (d *brokerDriver) Get(id string) jobstest.Job {
	job := get(d.pool, d.replica.broker, uuid.MustParse(id))
	return jobstest.Job{State: job.State, Attempt: job.Attempt, Errors: job.Errors}
}

func (d *brokerDriver) Retry(id string) {
	err := d.pool.InTx(context.Background(), db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		return d.replica.broker.Retry(ctx, tx, uuid.MustParse(id))
	})
	Expect(err).NotTo(HaveOccurred())
}

func (d *brokerDriver) Env(component string) runtime.Env {
	return runtime.Env{
		Name:      component,
		Core:      d.replica.client(component),
		PublicURL: &url.URL{Scheme: "http", Host: "localhost"},
		Logger:    slog.New(slog.NewTextHandler(GinkgoWriter, nil)).With("component", component),
		Meter:     noop.NewMeterProvider().Meter(component),
	}
}

// Start runs svc as the runtime does: it waits until the service is ready and
// fails the spec when Run returns while its context still runs.
func (d *brokerDriver) Start(svc runtime.Service) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var runErr error
	go func() {
		defer close(done)
		runErr = svc.Run(ctx)
	}()
	var once sync.Once
	stop = func() {
		once.Do(func() {
			cancel()
			<-done
		})
	}
	DeferCleanup(stop)

	Eventually(func(g Gomega) {
		select {
		case <-done:
			StopTrying(fmt.Sprintf("the service stopped before it was ready: %v", runErr)).Now()
		default:
		}
		g.Expect(svc.Ready()).To(Succeed())
	}).WithTimeout(5 * time.Second).WithPolling(5 * time.Millisecond).Should(Succeed())
	return stop
}

// dbProxy stands between a replica and Postgres, so a row can cut the database
// off for that replica only.
type dbProxy struct {
	listener net.Listener
	target   string

	mu    sync.Mutex
	isCut bool
	conns map[net.Conn]struct{}
}

// startProxy returns the proxy and the database URL that leads through it.
func startProxy(rawURL string) (*dbProxy, string) {
	u, err := url.Parse(rawURL)
	Expect(err).NotTo(HaveOccurred())
	target := u.Host
	if u.Port() == "" {
		target = net.JoinHostPort(u.Hostname(), "5432")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	Expect(err).NotTo(HaveOccurred())

	p := &dbProxy{listener: l, target: target, conns: map[net.Conn]struct{}{}}
	go p.serve()
	DeferCleanup(func() {
		_ = l.Close()
		p.cut()
	})

	proxied := *u
	proxied.Host = l.Addr().String()
	return p, proxied.String()
}

func (p *dbProxy) serve() {
	for {
		c, err := p.listener.Accept()
		if err != nil {
			return
		}
		go p.forward(c)
	}
}

func (p *dbProxy) forward(client net.Conn) {
	upstream, err := net.DialTimeout("tcp", p.target, 2*time.Second)
	if err != nil {
		_ = client.Close()
		return
	}
	if !p.track(client, upstream) {
		_ = client.Close()
		_ = upstream.Close()
		return
	}
	go p.pipe(upstream, client)
	p.pipe(client, upstream)
}

// track admits a connection pair unless the proxy is cut.
func (p *dbProxy) track(conns ...net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.isCut {
		return false
	}
	for _, c := range conns {
		p.conns[c] = struct{}{}
	}
	return true
}

func (p *dbProxy) pipe(dst, src net.Conn) {
	_, _ = io.Copy(dst, src)
	_ = dst.Close()
	_ = src.Close()
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.conns, dst)
	delete(p.conns, src)
}

// cut drops every open connection and refuses new ones, as a database under
// maintenance does.
func (p *dbProxy) cut() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.isCut = true
	for c := range p.conns {
		_ = c.Close()
	}
	clear(p.conns)
}

func (p *dbProxy) restore() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.isCut = false
}
