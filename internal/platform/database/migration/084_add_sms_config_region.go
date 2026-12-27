package migration

// AddSMSConfigRegion stores the AWS region an SNS configuration sends from
// (PLT-065). Without it the region came from the server's own environment.
var AddSMSConfigRegion = Migration{`
ALTER TABLE sms_config ADD COLUMN IF NOT EXISTS region VARCHAR(50) NOT NULL DEFAULT '';
`}
