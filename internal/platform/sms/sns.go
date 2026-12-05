package sms

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
)

type snsProvider struct{ client *sns.Client }

func newSNSProvider(ctx context.Context, cfg ProviderConfig) (Provider, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(cfg.SNSRegion))
	if err != nil {
		return nil, fmt.Errorf("sms/sns: load aws config: %w", err)
	}
	// The SNS API call takes the policy-checked client; the credential chain keeps
	// the SDK default (it may need instance metadata, which the policy never opens).
	return &snsProvider{client: sns.NewFromConfig(awsCfg, func(o *sns.Options) { o.HTTPClient = httpClient })}, nil
}

func (p *snsProvider) Send(ctx context.Context, to, body string) error {
	ctx, span := otel.Tracer("sms").Start(ctx, "sns.send")
	defer span.End()

	_, err := p.client.Publish(ctx, &sns.PublishInput{
		PhoneNumber: aws.String(to),
		Message:     aws.String(body),
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "sns send failed")
		return fmt.Errorf("sms/sns: %w", err)
	}
	span.SetStatus(codes.Ok, "")
	return nil
}
