import i18n from "@/i18n"

export const WEBHOOKS_LIST_URL = "/events?tab=webhooks"

export const webhooksBackState = () => ({
  from: WEBHOOKS_LIST_URL,
  backLabel: i18n.t("webhooks.navigation.backToList"),
})

export const webhookDetailState = (webhookId: string) => ({
  from: `/webhooks/${webhookId}`,
  backLabel: i18n.t("webhooks.navigation.backToDetails"),
})
