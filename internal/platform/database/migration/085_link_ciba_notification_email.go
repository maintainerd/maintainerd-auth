package migration

// LinkCIBANotificationEmail gives the approval email the link it was missing
// (OAU-050): it named a "login portal" that has no list of requests, so nobody
// could answer one. Only the sentence of the seeded template is replaced; a
// template that a tenant rewrote stays as it is.
var LinkCIBANotificationEmail = Migration{`
UPDATE email_templates
SET body_html = REPLACE(body_html,
        '<p>Please approve or deny this request in your authenticator app or the login portal.</p>',
        '<p>Open the request to approve or deny it. If you did not just try to sign in, deny it.</p>
<p><a href="{{.ApproveURL}}">Open the request</a></p>
<p style="word-break: break-all;">{{.ApproveURL}}</p>'),
    body_plain = REPLACE(body_plain,
        'Please approve or deny this request in your authenticator app or the login portal.',
        'Open the request to approve or deny it. If you did not just try to sign in, deny it.

{{.ApproveURL}}'),
    parameters_doc = parameters_doc || E'\n| ` + "`{{.ApproveURL}}`" + ` | Page where the person approves or denies the request |',
    updated_at = now()
WHERE name = 'user:ciba:notification' AND body_html LIKE '%Please approve or deny this request in your authenticator app or the login portal.%';
`}
