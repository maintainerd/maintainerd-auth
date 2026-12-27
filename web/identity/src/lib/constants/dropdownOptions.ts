/**
 * Static dropdown options for form components
 * Centralized location for reusable select options
 */

import type { ParseKeys } from "i18next"
import type { SelectOption } from "@/components/form"
import i18n from "@/i18n"
import type { en } from "@/i18n/locales/en"

// The labels are getters, so a consumer that renders `option.label` reads it in
// the current language at render time, not the language at module load.
function translated(value: string, labelKey: ParseKeys): SelectOption {
  return {
    value,
    get label() { return i18n.t(labelKey) },
  }
}

type TimezoneId = keyof typeof en.components.timezones

// A timezone's label ("(UTC-08:00) Pacific Standard Time (Los Angeles)") is
// keyed in the catalog by its IANA id.
function timezone(value: TimezoneId): SelectOption {
  return translated(value, `components.timezones.${value}`)
}

/** What the form called a stored value; the value itself when it has no option. */
export function optionLabel(options: SelectOption[], value: string | null | undefined): string | undefined {
  return options.find((o) => o.value === value)?.label ?? (value || undefined)
}

// Gender options for profile forms
export const genderOptions: SelectOption[] = [
  translated("male", "components.dropdownOptions.gender.male"),
  translated("female", "components.dropdownOptions.gender.female"),
  translated("other", "components.dropdownOptions.gender.other"),
  translated("prefer_not_to_say", "components.dropdownOptions.gender.preferNotToSay"),
]

// Timezone options sorted by UTC offset
export const timezoneOptions: SelectOption[] = [
  // UTC-12:00
  timezone("Pacific/Baker_Island"),

  // UTC-11:00
  timezone("Pacific/Midway"),
  timezone("Pacific/Niue"),

  // UTC-10:00
  timezone("Pacific/Honolulu"),
  timezone("Pacific/Tahiti"),
  timezone("Pacific/Rarotonga"),

  // UTC-09:30
  timezone("Pacific/Marquesas"),

  // UTC-09:00
  timezone("America/Anchorage"),
  timezone("America/Juneau"),
  timezone("Pacific/Gambier"),

  // UTC-08:00
  timezone("America/Los_Angeles"),
  timezone("America/Vancouver"),
  timezone("America/Tijuana"),
  timezone("America/Seattle"),
  timezone("America/San_Francisco"),

  // UTC-07:00
  timezone("America/Denver"),
  timezone("America/Phoenix"),
  timezone("America/Calgary"),
  timezone("America/Edmonton"),
  timezone("America/Boise"),

  // UTC-06:00
  timezone("America/Chicago"),
  timezone("America/Mexico_City"),
  timezone("America/Winnipeg"),
  timezone("America/Guatemala"),
  timezone("America/Belize"),
  timezone("America/Costa_Rica"),

  // UTC-05:00
  timezone("America/New_York"),
  timezone("America/Toronto"),
  timezone("America/Montreal"),
  timezone("America/Detroit"),
  timezone("America/Indianapolis"),
  timezone("America/Louisville"),
  timezone("America/Cancun"),
  timezone("America/Panama"),
  timezone("America/Bogota"),
  timezone("America/Lima"),

  // UTC-04:00
  timezone("America/Halifax"),
  timezone("America/Santiago"),
  timezone("America/Caracas"),
  timezone("America/La_Paz"),
  timezone("America/Guyana"),
  timezone("Atlantic/Bermuda"),

  // UTC-03:30
  timezone("America/St_Johns"),

  // UTC-03:00
  timezone("America/Sao_Paulo"),
  timezone("America/Rio_de_Janeiro"),
  timezone("America/Argentina/Buenos_Aires"),
  timezone("America/Montevideo"),
  timezone("America/Asuncion"),
  timezone("America/Paramaribo"),
  timezone("Atlantic/Stanley"),

  // UTC-02:00
  timezone("Atlantic/South_Georgia"),
  timezone("America/Noronha"),

  // UTC-01:00
  timezone("Atlantic/Azores"),
  timezone("Atlantic/Cape_Verde"),

  // UTC+00:00
  timezone("UTC"),
  timezone("Europe/London"),
  timezone("Europe/Dublin"),
  timezone("Europe/Lisbon"),
  timezone("Atlantic/Reykjavik"),
  timezone("Africa/Accra"),
  timezone("Africa/Dakar"),
  timezone("Africa/Abidjan"),

  // UTC+01:00
  timezone("Europe/Paris"),
  timezone("Europe/Berlin"),
  timezone("Europe/Rome"),
  timezone("Europe/Madrid"),
  timezone("Europe/Amsterdam"),
  timezone("Europe/Brussels"),
  timezone("Europe/Zurich"),
  timezone("Europe/Vienna"),
  timezone("Europe/Stockholm"),
  timezone("Europe/Oslo"),
  timezone("Europe/Copenhagen"),
  timezone("Europe/Warsaw"),
  timezone("Europe/Prague"),
  timezone("Europe/Budapest"),
  timezone("Europe/Belgrade"),
  timezone("Europe/Zagreb"),
  timezone("Europe/Ljubljana"),
  timezone("Europe/Bratislava"),
  timezone("Africa/Lagos"),
  timezone("Africa/Casablanca"),
  timezone("Africa/Algiers"),
  timezone("Africa/Tunis"),

  // UTC+02:00
  timezone("Europe/Helsinki"),
  timezone("Europe/Bucharest"),
  timezone("Europe/Athens"),
  timezone("Europe/Sofia"),
  timezone("Europe/Riga"),
  timezone("Europe/Tallinn"),
  timezone("Europe/Vilnius"),
  timezone("Europe/Kiev"),
  timezone("Asia/Jerusalem"),
  timezone("Asia/Beirut"),
  timezone("Asia/Damascus"),
  timezone("Africa/Johannesburg"),
  timezone("Africa/Cape_Town"),
  timezone("Africa/Cairo"),
  timezone("Africa/Khartoum"),

  // UTC+03:00
  timezone("Europe/Istanbul"),
  timezone("Europe/Moscow"),
  timezone("Europe/Minsk"),
  timezone("Asia/Riyadh"),
  timezone("Asia/Kuwait"),
  timezone("Asia/Qatar"),
  timezone("Asia/Bahrain"),
  timezone("Asia/Baghdad"),
  timezone("Africa/Nairobi"),
  timezone("Africa/Addis_Ababa"),
  timezone("Africa/Dar_es_Salaam"),
  timezone("Africa/Kampala"),
  

  // UTC+03:30
  timezone("Asia/Tehran"),

  // UTC+04:00
  timezone("Asia/Dubai"),
  timezone("Asia/Muscat"),
  timezone("Asia/Baku"),
  timezone("Asia/Tbilisi"),
  timezone("Asia/Yerevan"),

  // UTC+04:30
  timezone("Asia/Kabul"),

  // UTC+05:00
  timezone("Asia/Karachi"),
  timezone("Asia/Tashkent"),
  timezone("Asia/Dushanbe"),
  timezone("Asia/Ashgabat"),
  timezone("Asia/Samarkand"),

  // UTC+05:30
  timezone("Asia/Kolkata"),
  timezone("Asia/Colombo"),

  // UTC+05:45
  timezone("Asia/Kathmandu"),

  // UTC+06:00
  timezone("Asia/Dhaka"),
  timezone("Asia/Almaty"),
  timezone("Asia/Bishkek"),
  timezone("Asia/Thimphu"),

  // UTC+06:30
  timezone("Asia/Yangon"),
  timezone("Indian/Cocos"),

  // UTC+07:00
  timezone("Asia/Bangkok"),
  timezone("Asia/Ho_Chi_Minh"),
  timezone("Asia/Jakarta"),
  timezone("Asia/Phnom_Penh"),
  timezone("Asia/Vientiane"),

  // UTC+08:00
  timezone("Asia/Shanghai"),
  timezone("Asia/Hong_Kong"),
  timezone("Asia/Taipei"),
  timezone("Asia/Singapore"),
  timezone("Asia/Kuala_Lumpur"),
  timezone("Asia/Manila"),
  timezone("Asia/Brunei"),
  timezone("Asia/Ulaanbaatar"),
  timezone("Australia/Perth"),
  

  // UTC+09:00
  timezone("Asia/Tokyo"),
  timezone("Asia/Seoul"),
  timezone("Asia/Pyongyang"),
  timezone("Pacific/Palau"),

  // UTC+09:30
  timezone("Australia/Adelaide"),
  timezone("Australia/Darwin"),

  // UTC+10:00
  timezone("Australia/Sydney"),
  timezone("Australia/Melbourne"),
  timezone("Australia/Brisbane"),
  timezone("Australia/Hobart"),
  timezone("Australia/Canberra"),
  timezone("Pacific/Guam"),
  timezone("Pacific/Port_Moresby"),
  timezone("Pacific/Chuuk"),

  // UTC+10:30
  timezone("Australia/Lord_Howe"),

  // UTC+11:00
  timezone("Pacific/Noumea"),
  timezone("Pacific/Pohnpei"),
  timezone("Pacific/Kosrae"),
  timezone("Pacific/Norfolk"),

  // UTC+12:00
  timezone("Pacific/Auckland"),
  timezone("Pacific/Wellington"),
  timezone("Pacific/Fiji"),
  timezone("Pacific/Tarawa"),
  timezone("Pacific/Majuro"),
  timezone("Pacific/Nauru"),
  timezone("Pacific/Tuvalu"),
  timezone("Pacific/Wake"),
  timezone("Pacific/Wallis"),

  // UTC+12:45
  timezone("Pacific/Chatham"),

  // UTC+13:00
  timezone("Pacific/Tongatapu"),
  timezone("Pacific/Apia"),
  timezone("Pacific/Enderbury"),
  timezone("Pacific/Fakaofo"),

  // UTC+14:00
  timezone("Pacific/Kiritimati")
]

// Language options - Currently only US English is available
// Language options (BCP-47). Intentionally limited to English for now;
// add more entries here as localisation lands — every consumer picks them up.
export const languageOptions: SelectOption[] = [
  translated("en-US", "components.dropdownOptions.language.enUS"),
]
