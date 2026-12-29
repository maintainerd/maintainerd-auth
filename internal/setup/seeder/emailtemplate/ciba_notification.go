package emailtemplate

const CIBANotificationEmailHTML = `<!DOCTYPE html>
<html>
<body style="font-family: Arial, sans-serif; text-align: center;">
{{if .LogoURL}}<img src="{{.LogoURL}}" alt="Logo" style="max-height: 50px; margin: 20px auto;" />{{end}}
<h2>Authentication Request</h2>
<p><strong>{{.ClientName}}</strong> is requesting access to your account.</p>
{{if .BindingMessage}}<p>Message: <strong>{{.BindingMessage}}</strong></p>{{end}}
<p>Open the request to approve or deny it. If you did not just try to sign in, deny it.</p>
<p><a href="{{.ApproveURL}}" style="display: inline-block; margin-top: 20px; padding: 12px 20px; background: {{.BrandColor}}; color: {{.BrandTextColor}}; text-decoration: none; border-radius: 4px;">Open the request</a></p>
<p style="font-size: 12px; color: #555;">If the button does not work, copy this address into your browser:<br/><a href="{{.ApproveURL}}" style="color: {{.BrandColor}}; word-break: break-all;">{{.ApproveURL}}</a></p>
</body>
</html>`

const CIBANotificationEmailPlain = `{{.ClientName}} is requesting access to your account.{{if .BindingMessage}} Message: {{.BindingMessage}}{{end}} Open the request to approve or deny it. If you did not just try to sign in, deny it.

{{.ApproveURL}}`
