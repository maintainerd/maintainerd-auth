package migration

// BrandColourInEmails gives the emails that were seeded with a fixed blue button
// the main colour of the tenant's theme (UIX-388). An email whose button already
// has another colour was edited and stays as it is.
var BrandColourInEmails = Migration{`
UPDATE email_templates
SET body_html = replace(replace(replace(body_html,
      'background: #007bff; color: #fff', 'background: {{.BrandColor}}; color: {{.BrandTextColor}}'),
      'background: #2563eb; color: #ffffff', 'background: {{.BrandColor}}; color: {{.BrandTextColor}}'),
      'color: #007bff', 'color: {{.BrandColor}}'),
    updated_at = now()
WHERE body_html LIKE '%#007bff%' OR body_html LIKE '%background: #2563eb; color: #ffffff%';
`, `
UPDATE email_templates
SET parameters_doc = rtrim(parameters_doc, E'\n') || E'\n' ||
      '| ` + "`{{.CompanyName}}`" + ` | The company name of the active theme |' || E'\n' ||
      '| ` + "`{{.BrandColor}}`" + ` | The main color of the active theme, for buttons and links |' || E'\n' ||
      '| ` + "`{{.BrandTextColor}}`" + ` | A text color that can be read on the main color |'
WHERE parameters_doc IS NOT NULL AND parameters_doc NOT LIKE '%BrandColor%';
`}
