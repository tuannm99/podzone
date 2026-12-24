package testkit

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const kafkaPort = "9092/tcp"

// Kafka is a broker of its own for one test, which may stop it.
func Kafka(t *testing.T) (brokers string, broker testcontainers.Container) {
	t.Helper()
	testcontainers.SkipIfProviderIsNotHealthy(t)
	port, err := freePort()
	if err != nil {
		t.Fatalf("looking for a port: %v", err)
	}
	brokers = fmt.Sprintf("127.0.0.1:%d", port)
	broker, err = testcontainers.Run(t.Context(), "apache/kafka-native:4.1.0",
		testcontainers.WithExposedPorts(kafkaPort),
		// Kafka tells its clients where it is, so the port has to be known before.
		testcontainers.WithHostConfigModifier(func(host *container.HostConfig) {
			host.PortBindings = network.PortMap{network.MustParsePort(kafkaPort): {{
				HostIP: netip.MustParseAddr("127.0.0.1"), HostPort: fmt.Sprint(port),
			}}}
		}),
		testcontainers.WithEnv(map[string]string{
			"KAFKA_NODE_ID": "1", "KAFKA_PROCESS_ROLES": "broker,controller",
			"KAFKA_LISTENERS":            "PLAINTEXT://:9092,CONTROLLER://:9093,INTERNAL://:9094",
			"KAFKA_ADVERTISED_LISTENERS": "PLAINTEXT://" + brokers + ",INTERNAL://localhost:9094",
			// It asks itself about transactions, and in there it is not at the port of the test.
			"KAFKA_INTER_BROKER_LISTENER_NAME":               "INTERNAL",
			"KAFKA_CONTROLLER_LISTENER_NAMES":                "CONTROLLER",
			"KAFKA_LISTENER_SECURITY_PROTOCOL_MAP":           "CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT,INTERNAL:PLAINTEXT",
			"KAFKA_CONTROLLER_QUORUM_VOTERS":                 "1@localhost:9093",
			"KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR":         "1",
			"KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR": "1",
			"KAFKA_TRANSACTION_STATE_LOG_MIN_ISR":            "1",
			"KAFKA_GROUP_INITIAL_REBALANCE_DELAY_MS":         "0",
		}),
		testcontainers.WithWaitStrategy(wait.ForLog("Kafka Server started").WithStartupTimeout(startTimeout)))
	testcontainers.CleanupContainer(t, broker)
	if err != nil {
		t.Fatalf("starting kafka: %v", err)
	}
	return brokers, broker
}

func freePort() (int, error) {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}
