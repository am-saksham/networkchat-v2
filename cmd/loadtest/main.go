package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/am-saksham/networkchat-v2/internal/auth"
	chatpb "github.com/am-saksham/networkchat-v2/internal/proto/gen"
	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"
)

func main() {
	wsURL := flag.String("url", "wss://localhost/ws/connect", "WebSocket endpoint URL")
	secret := flag.String("secret", os.Getenv("JWT_SECRET"), "JWT signing secret (defaults to JWT_SECRET env)")
	roomID := flag.String("room", "lounge:general", "Room ID to join and benchmark")
	conns := flag.Int("conns", 200, "Number of concurrent WebSocket connections")
	duration := flag.Duration("duration", 15*time.Second, "Test duration after all connections are established")
	interval := flag.Duration("interval", 3*time.Second, "Send interval per connection")
	insecure := flag.Bool("insecure", true, "Skip TLS certificate verification (for local Caddy)")
	flag.Parse()

	if *secret == "" {
		fmt.Fprintln(os.Stderr, "error: -secret or JWT_SECRET env var is required")
		os.Exit(1)
	}

	jwtMgr := auth.NewJWTManager(*secret)
	httpClient := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig:     &tls.Config{InsecureSkipVerify: *insecure},
			MaxIdleConnsPerHost: *conns,
		},
	}

	var (
		mu              sync.Mutex
		connectLats     = make([]time.Duration, 0, *conns)
		ackLats         = make([]time.Duration, 0, *conns*5)
		fanoutLats      = make([]time.Duration, 0, *conns*20)
		connectErrors   atomic.Int64
		sendErrors      atomic.Int64
		msgsSent        atomic.Int64
		acksReceived    atomic.Int64
		fanoutReceived  atomic.Int64
		serverErrors    atomic.Int64
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var readyWG sync.WaitGroup
	var doneWG sync.WaitGroup
	startGate := make(chan struct{})

	fmt.Printf("Ramping up %d WebSocket connections to %s (room=%s)...\n", *conns, *wsURL, *roomID)
	rampStart := time.Now()

	// Limit concurrent dial bursts slightly so local TLS doesn't drop SYN packets.
	sem := make(chan struct{}, 64)

	for i := range *conns {
		readyWG.Add(1)
		doneWG.Add(1)

		go func(idx int) {
			defer doneWG.Done()

			userID := fmt.Sprintf("lt-user-%05d", idx)
			username := fmt.Sprintf("lt_%05d", idx)
			pair, err := jwtMgr.GenerateTokenPair(userID, username)
			if err != nil {
				connectErrors.Add(1)
				readyWG.Done()
				return
			}

			sem <- struct{}{}
			dialStart := time.Now()
			ws, _, err := websocket.Dial(ctx, *wsURL+"?token="+pair.AccessToken, &websocket.DialOptions{
				HTTPClient: httpClient,
			})
			<-sem
			if err != nil {
				connectErrors.Add(1)
				readyWG.Done()
				return
			}
			ws.SetReadLimit(1024 * 1024)

			// Join target room
			joinBytes, _ := proto.Marshal(&chatpb.ClientEnvelope{
				RequestId: 1,
				Payload: &chatpb.ClientEnvelope_JoinRoom{
					JoinRoom: &chatpb.JoinRoom{RoomId: *roomID},
				},
			})
			if err := ws.Write(ctx, websocket.MessageBinary, joinBytes); err != nil {
				connectErrors.Add(1)
				_ = ws.Close(websocket.StatusNormalClosure, "")
				readyWG.Done()
				return
			}

			mu.Lock()
			connectLats = append(connectLats, time.Since(dialStart))
			mu.Unlock()
			readyWG.Done()

			var pendingMu sync.Mutex
			pending := make(map[string]time.Time)

			// Reader goroutine
			go func() {
				for {
					_, data, err := ws.Read(ctx)
					if err != nil {
						return
					}
					env := &chatpb.ServerEnvelope{}
					if err := proto.Unmarshal(data, env); err != nil {
						continue
					}
					now := time.Now()
					switch p := env.Payload.(type) {
					case *chatpb.ServerEnvelope_Ack:
						acksReceived.Add(1)
						pendingMu.Lock()
						sentAt, ok := pending[p.Ack.GetClientMsgId()]
						if ok {
							delete(pending, p.Ack.GetClientMsgId())
						}
						pendingMu.Unlock()
						if ok {
							mu.Lock()
							ackLats = append(ackLats, now.Sub(sentAt))
							mu.Unlock()
						}
					case *chatpb.ServerEnvelope_Message:
						fanoutReceived.Add(1)
						content := p.Message.GetContent()
						if sep := strings.LastIndex(content, "|"); sep != -1 {
							if ns, err := strconv.ParseInt(content[sep+1:], 10, 64); err == nil {
								d := time.Duration(now.UnixNano() - ns)
								if d >= 0 && d < 30*time.Second {
									mu.Lock()
									fanoutLats = append(fanoutLats, d)
									mu.Unlock()
								}
							}
						}
					case *chatpb.ServerEnvelope_Error:
						serverErrors.Add(1)
					}
				}
			}()

			<-startGate

			// Stagger initial send to avoid thundering herd
			jitter := time.Duration(rand.Int64N(int64(*interval)))
			select {
			case <-ctx.Done():
				_ = ws.Close(websocket.StatusNormalClosure, "done")
				return
			case <-time.After(jitter):
			}

			ticker := time.NewTicker(*interval)
			defer ticker.Stop()
			var seq uint64 = 2

			for {
				clientMsgID := fmt.Sprintf("%s-%d", userID, seq)
				payload := fmt.Sprintf("lt|%d", time.Now().UnixNano())
				frame, _ := proto.Marshal(&chatpb.ClientEnvelope{
					RequestId: seq,
					Payload: &chatpb.ClientEnvelope_SendMsg{
						SendMsg: &chatpb.SendMessage{
							RoomId:      *roomID,
							Content:     payload,
							ClientMsgId: clientMsgID,
						},
					},
				})
				seq++

				pendingMu.Lock()
				pending[clientMsgID] = time.Now()
				pendingMu.Unlock()

				if err := ws.Write(ctx, websocket.MessageBinary, frame); err != nil {
					sendErrors.Add(1)
					break
				}
				msgsSent.Add(1)

				select {
				case <-ctx.Done():
					_ = ws.Close(websocket.StatusNormalClosure, "done")
					return
				case <-ticker.C:
				}
			}
		}(i)
	}

	readyWG.Wait()
	fmt.Printf("Connected %d/%d clients in %s. Running benchmark for %s...\n",
		len(connectLats), *conns, time.Since(rampStart).Round(time.Millisecond), *duration)

	benchStart := time.Now()
	close(startGate)
	time.Sleep(*duration)
	cancel()
	doneWG.Wait()
	elapsed := time.Since(benchStart).Seconds()

	fmt.Println("\n=== NetworkChat v2 Load Test Results ===")
	fmt.Printf("Connections:   %d ok, %d failed\n", len(connectLats), connectErrors.Load())
	fmt.Printf("Messages sent: %d (%.1f msgs/sec)\n", msgsSent.Load(), float64(msgsSent.Load())/elapsed)
	fmt.Printf("ACKs received: %d | Fan-out deliveries: %d (%.1f deliveries/sec)\n",
		acksReceived.Load(), fanoutReceived.Load(), float64(fanoutReceived.Load())/elapsed)
	fmt.Printf("Send errors:   %d | Server errors (rate-limit/etc): %d\n\n", sendErrors.Load(), serverErrors.Load())

	printStats("Connect/Join Latency", connectLats)
	printStats("Send -> ACK Latency ", ackLats)
	printStats("End-to-End Fan-Out  ", fanoutLats)
}

func printStats(label string, samples []time.Duration) {
	if len(samples) == 0 {
		fmt.Printf("%s: no samples\n", label)
		return
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	pct := func(p float64) time.Duration {
		idx := int(float64(len(samples)-1) * p)
		return samples[idx].Round(time.Microsecond)
	}
	fmt.Printf("%s (n=%d): p50=%s  p95=%s  p99=%s  max=%s\n",
		label, len(samples), pct(0.50), pct(0.95), pct(0.99), samples[len(samples)-1].Round(time.Microsecond))
}
