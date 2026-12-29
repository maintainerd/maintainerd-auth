package migration

// ThemesHoldOnlyChanges takes the old default look out of every saved theme
// (UIX-387). Up to v0.2.1 a theme held all of its about 300 values, changed or
// not, so it kept the look of the day it was saved. The look is in the apps now
// and a theme goes over it, so what stays is what somebody changed.
//
// A value that equals the default of v0.2.0 and v0.2.1 was not a choice: the
// editor filled it in. "dark" is compared with its own default, all others with
// "default", which is what the editor started from. That leaves "light" the light
// top bar, its only difference.
var ThemesHoldOnlyChanges = Migration{`
CREATE OR REPLACE FUNCTION mdauth_jsonb_minus(own jsonb, base jsonb) RETURNS jsonb LANGUAGE sql IMMUTABLE AS $fn$
  SELECT COALESCE(jsonb_object_agg(key, value), '{}'::jsonb) FROM (
    SELECT o.key,
           CASE WHEN jsonb_typeof(o.value) = 'object' AND jsonb_typeof(base -> o.key) = 'object'
                THEN mdauth_jsonb_minus(o.value, base -> o.key) ELSE o.value END AS value
    FROM jsonb_each(own) o
    WHERE base -> o.key IS NULL OR o.value <> base -> o.key
  ) kept WHERE value <> '{}'::jsonb
$fn$;
`, `
CREATE OR REPLACE FUNCTION mdauth_jsonb_merge(base jsonb, over jsonb) RETURNS jsonb LANGUAGE sql IMMUTABLE AS $fn$
  SELECT COALESCE(jsonb_object_agg(COALESCE(b.key, o.key),
    CASE WHEN jsonb_typeof(b.value) = 'object' AND jsonb_typeof(o.value) = 'object'
         THEN mdauth_jsonb_merge(b.value, o.value) ELSE COALESCE(o.value, b.value) END), '{}'::jsonb)
  FROM jsonb_each(base) b FULL JOIN jsonb_each(over) o ON b.key = o.key
$fn$;
`, `
UPDATE branding b
SET metadata =
      (b.metadata - 'colors' - 'font' - 'effects' - 'components')
      || mdauth_jsonb_minus(
           jsonb_strip_nulls(jsonb_build_object(
             'colors', b.metadata -> 'colors', 'font', b.metadata -> 'font',
             'effects', b.metadata -> 'effects', 'components', b.metadata -> 'components')),
           CASE WHEN b.is_system AND b.name = 'dark' THEN mdauth_jsonb_merge(l.look, l.dark) ELSE l.look END)
      || CASE WHEN b.is_system AND b.name = 'dark' AND NOT b.metadata ? 'mode' THEN '{"mode":"dark"}'::jsonb ELSE '{}'::jsonb END
FROM (SELECT '` + releasedLook + `'::jsonb AS look, '` + releasedDark + `'::jsonb AS dark) l
WHERE jsonb_typeof(b.metadata) = 'object';
`, `
DROP FUNCTION mdauth_jsonb_minus(jsonb, jsonb);
`, `
DROP FUNCTION mdauth_jsonb_merge(jsonb, jsonb);
`}

// releasedLook is the "default" theme of v0.2.0 and v0.2.1; releasedDark is
// what "dark" had different.
const releasedLook = `{"colors":{"accent":"#e9edf3","appBackground":"#f6f7f9","authDecorativeDark":"#000000","authDecorativeLight":"#ffffff",
"authFormPanelBackground":"#ffffff","authFormPanelBorder":"#dce1e8","authFormPanelText":"#1f252e","authPageBackground":"#f6f7f9",
"authProgressPanelBackground":"#ffffff","authSecurityPanelBackground":"#ffffff","authVisualPanelBackground":"#2563eb",
"authVisualPanelOverlay":"#0f172a","authVisualPanelText":"#ffffff","border":"#dce1e8","cardBackground":"#ffffff","primary":"#2563eb",
"secondary":"#f0f2f5","sidePanelBackground":"#f6f7f9","sidePanelBorder":"#cfd6e0","sidePanelChevron":"#7b8797","sidePanelItemActiveIcon":"#2563eb",
"sidePanelItemHoverText":"#1f252e","sidePanelItemIcon":"#5a6576","sidePanelItemIconHover":"#2d3748","sidePanelSectionText":"#5a6576",
"textMuted":"#5a6576","textPrimary":"#1f252e","topPanelBackground":"#0f172a","topPanelBorder":"#1e293b","topPanelText":"#ffffff"},
"components":{"alert":{"background":"#ffffff","borderColor":"#dce1e8","borderRadius":"3px","borderThickness":"1px","hoverColor":"#ffffff","size":"md",
"textColor":"#1f252e"},"badges":{"in-progress":{"background":"#f6f7f9","borderColor":"#dce1e8","borderRadius":"3px","borderThickness":"1px",
"dotColor":"#c97a26","hoverColor":"#f6f7f9","size":"sm","textColor":"#1f252e"},"negative":{"background":"#f6f7f9","borderColor":"#dce1e8",
"borderRadius":"3px","borderThickness":"1px","dotColor":"#c72e2b","hoverColor":"#f6f7f9","size":"sm","textColor":"#1f252e"},
"neutral":{"background":"#f6f7f9","borderColor":"#dce1e8","borderRadius":"3px","borderThickness":"1px","dotColor":"#7b8797","hoverColor":"#f6f7f9",
"size":"sm","textColor":"#1f252e"},"positive":{"background":"#f6f7f9","borderColor":"#dce1e8","borderRadius":"3px","borderThickness":"1px",
"dotColor":"#2b9667","hoverColor":"#f6f7f9","size":"sm","textColor":"#1f252e"}},"card":{"background":"#ffffff","borderColor":"#dce1e8",
"borderRadius":"3px","borderThickness":"1px","hoverColor":"#f6f7f9","size":"md","textColor":"#1f252e"},"checkboxSubContainer":{"background":"#ffffff",
"borderColor":"#dce1e8","borderRadius":"3px","borderThickness":"1px","hoverColor":"#f6f7f9","size":"md","textColor":"#1f252e"},
"datePicker":{"background":"#ffffff","borderColor":"#d1d8e2","borderRadius":"3px","borderThickness":"1px","hoverColor":"#f6f7f9","size":"md",
"textColor":"#1f252e"},"destructiveButton":{"background":"#c72e2b","borderColor":"transparent","borderRadius":"3px","borderThickness":"0px",
"hoverColor":"#a92321","size":"md","textColor":"#ffffff"},"ghostButton":{"background":"transparent","borderColor":"transparent","borderRadius":"3px",
"borderThickness":"0px","hoverColor":"#e9edf3","size":"md","textColor":"#1f252e"},"iconContainer":{"background":"#f0f2f5","borderColor":"transparent",
"borderRadius":"3px","borderThickness":"0px","hoverColor":"#e9edf3","size":"md","textColor":"#5a6576"},"input":{"background":"#ffffff",
"borderColor":"#d1d8e2","borderRadius":"3px","borderThickness":"1px","hoverColor":"#f6f7f9","size":"md","textColor":"#1f252e"},
"listingItem":{"background":"#ffffff","borderColor":"#dce1e8","borderRadius":"3px","borderThickness":"1px","hoverColor":"#f6f7f9","size":"md",
"textColor":"#1f252e"},"listingItemIcon":{"background":"#f0f2f5","borderColor":"transparent","borderRadius":"3px","borderThickness":"0px",
"hoverColor":"#e9edf3","size":"md","textColor":"#5a6576"},"listingItemMeta":{"background":"transparent","borderColor":"transparent",
"borderRadius":"0px","borderThickness":"0px","hoverColor":"transparent","size":"sm","textColor":"#5a6576"},
"listingSubContainer":{"background":"#f6f7f9","borderColor":"#dce1e8","borderRadius":"3px","borderThickness":"1px","hoverColor":"#f6f7f9","size":"md",
"textColor":"#1f252e"},"optionCard":{"background":"#ffffff","borderColor":"#dce1e8","borderRadius":"3px","borderThickness":"1px","hoverColor":"#e9edf3",
"size":"md","textColor":"#1f252e"},"outlineButton":{"background":"#ffffff","borderColor":"#d1d8e2","borderRadius":"3px","borderThickness":"1px",
"hoverColor":"#e9edf3","size":"md","textColor":"#1f252e"},"primaryButton":{"background":"#2563eb","borderColor":"transparent","borderRadius":"3px",
"borderThickness":"0px","hoverColor":"#1d4ed8","size":"md","textColor":"#ffffff"},"secondaryButton":{"background":"#f0f2f5","borderColor":"transparent",
"borderRadius":"3px","borderThickness":"0px","hoverColor":"#e9edf3","size":"md","textColor":"#1f252e"},"sidePanelItem":{"background":"transparent",
"borderColor":"transparent","borderRadius":"3px","borderThickness":"0px","hoverColor":"#e9edf3","size":"md","textColor":"#475569"},
"sidePanelItemActive":{"background":"#e4eaf2","borderColor":"transparent","borderRadius":"3px","borderThickness":"0px","hoverColor":"#e4eaf2",
"size":"md","textColor":"#1f252e"},"sidePanelSectionLabel":{"background":"transparent","borderColor":"transparent","borderRadius":"3px",
"borderThickness":"0px","hoverColor":"transparent","size":"sm","textColor":"#5a6576"},"sidePanelSubItem":{"background":"transparent",
"borderColor":"transparent","borderRadius":"3px","borderThickness":"0px","hoverColor":"#e9edf3","size":"md","textColor":"#5a6576"},
"sidePanelSubItemActive":{"background":"#e4eaf2","borderColor":"transparent","borderRadius":"3px","borderThickness":"0px","hoverColor":"#e4eaf2",
"size":"md","textColor":"#1f252e"},"switch":{"background":"#2563eb","borderColor":"transparent","borderRadius":"999px","borderThickness":"0px",
"hoverColor":"#1d4ed8","size":"md","textColor":"#ffffff","thumbColor":"#ffffff","uncheckedBackground":"#838b98"},
"switchSubContainer":{"background":"#ffffff","borderColor":"#dce1e8","borderRadius":"3px","borderThickness":"1px","hoverColor":"#f6f7f9","size":"md",
"textColor":"#1f252e"},"tableCell":{"background":"transparent","borderColor":"transparent","borderRadius":"0px","borderThickness":"0px",
"hoverColor":"transparent","size":"md","textColor":"#1f252e"},"tableContainer":{"background":"#ffffff","borderColor":"#dce1e8","borderRadius":"3px",
"borderThickness":"1px","hoverColor":"#ffffff","size":"md","textColor":"#1f252e"},"tableHeader":{"background":"#f6f7f9","borderColor":"#dce1e8",
"borderRadius":"0px","borderThickness":"1px","hoverColor":"#f6f7f9","size":"md","textColor":"#5a6576"},"tableRow":{"background":"#ffffff",
"borderColor":"#dce1e8","borderRadius":"0px","borderThickness":"1px","hoverColor":"#f6f7f9","size":"md","textColor":"#1f252e"},
"textarea":{"background":"#ffffff","borderColor":"#d1d8e2","borderRadius":"3px","borderThickness":"1px","hoverColor":"#f6f7f9","size":"md",
"textColor":"#1f252e"},"topPanelControl":{"background":"rgba(255,255,255,0.05)","borderColor":"transparent","borderRadius":"3px",
"borderThickness":"0px","hoverColor":"rgba(255,255,255,0.10)","size":"md","textColor":"#cbd5e1"},"topPanelCreateButton":{"background":"#2563eb",
"borderColor":"transparent","borderRadius":"3px","borderThickness":"0px","hoverColor":"#1d4ed8","size":"md","textColor":"#ffffff"},
"topPanelDropdownTrigger":{"background":"rgba(255,255,255,0.05)","borderColor":"#334155","borderRadius":"3px","borderThickness":"1px",
"hoverColor":"rgba(255,255,255,0.10)","size":"md","textColor":"#cbd5e1"},"topPanelProfileTrigger":{"background":"rgba(255,255,255,0.05)",
"borderColor":"transparent","borderRadius":"3px","borderThickness":"0px","hoverColor":"rgba(255,255,255,0.10)","size":"md","textColor":"#ffffff"},
"topPanelSearchTrigger":{"background":"rgba(255,255,255,0.05)","borderColor":"#334155","borderRadius":"3px","borderThickness":"1px",
"hoverColor":"rgba(255,255,255,0.10)","size":"md","textColor":"#cbd5e1"}},
"effects":{"authFormPanelShadow":"0 1px 2px rgba(15,23,42,0.04), 0 16px 40px -20px rgba(15,23,42,0.25)"},
"font":{"family":"Inter, system-ui, sans-serif"}}`

const releasedDark = `{"colors":{"accent":"#262c34","appBackground":"#0d1117","authDecorativeDark":"#050914","authDecorativeLight":"#233149",
"authFormPanelBackground":"#151a21","authFormPanelBorder":"#2e333b","authFormPanelText":"#edf0f4","authPageBackground":"#0d1117",
"authProgressPanelBackground":"#151a21","authSecurityPanelBackground":"#151a21","authVisualPanelBackground":"#111827",
"authVisualPanelOverlay":"#020617","authVisualPanelText":"#f1f5f9","border":"#2e333b","cardBackground":"#151a21","primary":"#77a4f6",
"secondary":"#22272e","sidePanelBackground":"#0d1117","sidePanelBorder":"#3b4048","sidePanelChevron":"#8b939f","sidePanelItemActiveIcon":"#77a4f6",
"sidePanelItemHoverText":"#edf0f4","sidePanelItemIcon":"#9ca5b3","sidePanelItemIconHover":"#e2e8f0","sidePanelSectionText":"#9ca5b3",
"textMuted":"#9ca5b3","textPrimary":"#edf0f4","topPanelBackground":"#111827","topPanelBorder":"#1f2937"},"components":{"alert":{"background":"#151a21",
"borderColor":"#2e333b","hoverColor":"#151a21","textColor":"#edf0f4"},"badges":{"in-progress":{"background":"#0d1117","borderColor":"#2e333b",
"dotColor":"#e9b452","hoverColor":"#0d1117","textColor":"#edf0f4"},"negative":{"background":"#0d1117","borderColor":"#2e333b","dotColor":"#ed756e",
"hoverColor":"#0d1117","textColor":"#edf0f4"},"neutral":{"background":"#0d1117","borderColor":"#2e333b","dotColor":"#8b939f","hoverColor":"#0d1117",
"textColor":"#edf0f4"},"positive":{"background":"#0d1117","borderColor":"#2e333b","dotColor":"#50b584","hoverColor":"#0d1117","textColor":"#edf0f4"}},
"card":{"background":"#151a21","borderColor":"#2e333b","hoverColor":"#0d1117","textColor":"#edf0f4"},"checkboxSubContainer":{"background":"#151a21",
"borderColor":"#2e333b","hoverColor":"#0d1117","textColor":"#edf0f4"},"datePicker":{"background":"#151a21","borderColor":"#3b4048",
"hoverColor":"#0d1117","textColor":"#edf0f4"},"destructiveButton":{"background":"#ed756e","hoverColor":"#f58b84","textColor":"#1d0c0b"},
"ghostButton":{"hoverColor":"#262c34","textColor":"#edf0f4"},"iconContainer":{"background":"#22272e","hoverColor":"#262c34","textColor":"#9ca5b3"},
"input":{"background":"#151a21","borderColor":"#3b4048","hoverColor":"#0d1117","textColor":"#edf0f4"},"listingItem":{"background":"#151a21",
"borderColor":"#2e333b","hoverColor":"#0d1117","textColor":"#edf0f4"},"listingItemIcon":{"background":"#22272e","hoverColor":"#262c34",
"textColor":"#9ca5b3"},"listingItemMeta":{"textColor":"#9ca5b3"},"listingSubContainer":{"background":"#0d1117","borderColor":"#2e333b",
"hoverColor":"#0d1117","textColor":"#edf0f4"},"optionCard":{"background":"#151a21","borderColor":"#2e333b","hoverColor":"#262c34",
"textColor":"#edf0f4"},"outlineButton":{"background":"#151a21","borderColor":"#3b4048","hoverColor":"#262c34","textColor":"#edf0f4"},
"primaryButton":{"background":"#77a4f6","hoverColor":"#8eb4fb","textColor":"#091121"},"secondaryButton":{"background":"#22272e","hoverColor":"#262c34",
"textColor":"#edf0f4"},"sidePanelItem":{"hoverColor":"#262c34","textColor":"#cbd5e1"},"sidePanelItemActive":{"background":"#283040",
"hoverColor":"#283040","textColor":"#edf0f4"},"sidePanelSectionLabel":{"textColor":"#9ca5b3"},"sidePanelSubItem":{"hoverColor":"#262c34",
"textColor":"#9ca5b3"},"sidePanelSubItemActive":{"background":"#283040","hoverColor":"#283040","textColor":"#edf0f4"},"switch":{"background":"#77a4f6",
"hoverColor":"#8eb4fb","thumbColor":"#edf0f4","uncheckedBackground":"#656c78"},"switchSubContainer":{"background":"#151a21","borderColor":"#2e333b",
"hoverColor":"#0d1117","textColor":"#edf0f4"},"tableCell":{"textColor":"#edf0f4"},"tableContainer":{"background":"#151a21","borderColor":"#2e333b",
"hoverColor":"#151a21","textColor":"#edf0f4"},"tableHeader":{"background":"#0d1117","borderColor":"#2e333b","hoverColor":"#0d1117",
"textColor":"#9ca5b3"},"tableRow":{"background":"#151a21","borderColor":"#2e333b","hoverColor":"#0d1117","textColor":"#edf0f4"},
"textarea":{"background":"#151a21","borderColor":"#3b4048","hoverColor":"#0d1117","textColor":"#edf0f4"},"topPanelCreateButton":{"background":"#77a4f6",
"hoverColor":"#8eb4fb","textColor":"#091121"},"topPanelSearchTrigger":{"borderColor":"#374151"}},
"effects":{"authFormPanelShadow":"0 1px 2px rgba(0,0,0,0.18), 0 18px 48px -24px rgba(0,0,0,0.72)"}}`
