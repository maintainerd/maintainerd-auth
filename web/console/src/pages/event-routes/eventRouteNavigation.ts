import i18n from "@/i18n"

export const EVENT_ROUTES_LIST_URL = "/events?tab=routes"

export const eventRoutesBackState = () => ({
  from: EVENT_ROUTES_LIST_URL,
  backLabel: i18n.t("eventRoutes.navigation.backToList"),
})
