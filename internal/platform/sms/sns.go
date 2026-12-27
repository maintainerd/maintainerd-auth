package sms

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	snstypes "github.com/aws/aws-sdk-go-v2/service/sns/types"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
)

type snsProvider struct {
	client   *sns.Client
	senderID string
}

// newSNSProvider signs with the stored access key. Without one it uses the
// server's own AWS credentials, such as an instance role.
func newSNSProvider(ctx context.Context, cfg ProviderConfig) (Provider, error) {
	options := []func(*awsconfig.LoadOptions) error{awsconfig.WithRegion(cfg.SNSRegion)}
	if cfg.SNSAccessKey != "" {
		options = append(options, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.SNSAccessKey, cfg.SNSSecretKey, "")))
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, options...)
	if err != nil {
		return nil, fmt.Errorf("sms/sns: load aws config: %w", err)
	}
	// The SNS API call takes the policy-checked client; the credential chain keeps
	// the SDK default (it may need instance metadata, which the policy never opens).
	client := sns.NewFromConfig(awsCfg, func(o *sns.Options) { o.HTTPClient = httpClient })
	return &snsProvider{client: client, senderID: cfg.SNSSenderID}, nil
}

// message is the publish request. Codes and alerts are transactional: AWS
// delivers those first and does not hold them back as marketing.
func (p *snsProvider) message(to, body string) *sns.PublishInput {
	text := func(v string) snstypes.MessageAttributeValue {
		return snstypes.MessageAttributeValue{DataType: aws.String("String"), StringValue: aws.String(v)}
	}
	attributes := map[string]snstypes.MessageAttributeValue{"AWS.SNS.SMS.SMSType": text("Transactional")}
	if p.senderID != "" {
		attributes["AWS.SNS.SMS.SenderID"] = text(p.senderID)
	}
	return &sns.PublishInput{PhoneNumber: aws.String(to), Message: aws.String(body), MessageAttributes: attributes}
}

func (p *snsProvider) Send(ctx context.Context, to, body string) error {
	ctx, span := otel.Tracer("sms").Start(ctx, "sns.send")
	defer span.End()

	if _, err := p.client.Publish(ctx, p.message(to, body)); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "sns send failed")
		return fmt.Errorf("sms/sns: %w", err)
	}
	span.SetStatus(codes.Ok, "")
	return nil
}
