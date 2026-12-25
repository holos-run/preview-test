package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"log"
	"os"
	"time"

	"go.temporal.io/api/common/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

// Greet is the workflow. It only calls steps.
func Greet(ctx workflow.Context, name string) (greeting string, err error) {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: time.Minute})
	// A signal ends the wait early, and its text is in the result.
	var note string
	workflow.GetSignalChannel(ctx, "note").ReceiveWithTimeout(ctx, 45*time.Second, &note)
	if err = workflow.ExecuteActivity(ctx, SayHello, name).Get(ctx, &greeting); err == nil {
		greeting += " (note: " + note + ")"
	}
	return
}

// SayHello is the step. key is the same each time it is repeated: give it to
// the system that you call, or look for it before you write.
func SayHello(ctx context.Context, name string) (string, error) {
	i := activity.GetInfo(ctx)
	key := i.WorkflowExecution.RunID + "/" + i.ActivityID
	activity.GetLogger(ctx).Info("say hello", "key", key)
	return "Hi, " + name + "!", nil
}

// sealed encrypts inputs and results before they leave the pod.
type sealed struct{ cipher.AEAD }

func (s sealed) Encode(in []*common.Payload) (out []*common.Payload, err error) {
	for _, p := range in {
		b, err := p.Marshal()
		if err != nil {
			return nil, err
		}
		out = append(out, &common.Payload{Metadata: map[string][]byte{"encoding": []byte("binary/encrypted")}, Data: s.Seal(nil, nil, b, nil)})
	}
	return
}

func (s sealed) Decode(in []*common.Payload) (out []*common.Payload, err error) {
	for _, p := range in {
		if string(p.Metadata["encoding"]) == "binary/encrypted" {
			b, err := s.Open(nil, nil, p.Data, nil)
			if err != nil {
				return nil, err
			}
			p = &common.Payload{}
			if err := p.Unmarshal(b); err != nil {
				return nil, err
			}
		}
		out = append(out, p)
	}
	return
}

func must[T any](v T, err error) T {
	if err != nil {
		log.Fatal(err)
	}
	return v
}

func main() {
	key := must(base64.StdEncoding.DecodeString(os.Getenv("ENCRYPTION_KEY")))
	gcm := must(cipher.NewGCMWithRandomNonce(must(aes.NewCipher(key))))
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(must(os.ReadFile(os.Getenv("TEMPORAL_TLS_SERVER_CA_CERT_PATH"))))
	c := must(client.Dial(client.Options{
		HostPort:          os.Getenv("TEMPORAL_ADDRESS"),
		Namespace:         os.Getenv("TEMPORAL_NAMESPACE"),
		ConnectionOptions: client.ConnectionOptions{TLS: &tls.Config{RootCAs: roots}},
		// The token is short-lived, so each call reads the file again.
		Credentials: client.NewAPIKeyDynamicCredentials(func(context.Context) (string, error) {
			token, err := os.ReadFile("/var/run/temporal/token")
			return string(token), err
		}),
		DataConverter: converter.NewCodecDataConverter(converter.GetDefaultDataConverter(), sealed{gcm}),
	}))
	w := worker.New(c, "hello", worker.Options{DeploymentOptions: worker.DeploymentOptions{
		UseVersioning: true,
		Version:       worker.WorkerDeploymentVersion{DeploymentName: os.Getenv("TEMPORAL_DEPLOYMENT_NAME"), BuildID: os.Getenv("TEMPORAL_WORKER_BUILD_ID")},
		// A run stays on the version that it started on.
		DefaultVersioningBehavior: workflow.VersioningBehaviorPinned,
	}})
	w.RegisterWorkflow(Greet)
	w.RegisterActivity(SayHello)
	if err := w.Run(worker.InterruptCh()); err != nil {
		log.Fatal(err)
	}
}
