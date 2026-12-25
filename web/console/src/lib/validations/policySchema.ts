/**
 * Policy Validation Schema
 * Validation rules for policy forms using Yup
 */

import * as yup from 'yup'
import { lazyT } from '@/i18n'
import { minChars, maxChars } from './stringLength'

/**
 * Policy statement schema
 */
export const policyStatementSchema = yup.object({
  // Optional statement id (internal/iam/validation_policy.go policySidPattern).
  sid: yup
    .string()
    .test(maxChars(128, lazyT('validation.policy.sidMax', { max: 128 })))
    .matches(/^[A-Za-z0-9_.-]*$/, lazyT('validation.policy.sidPattern')),
  effect: yup
    .string()
    .oneOf(['allow', 'deny'], lazyT('validation.policy.effectInvalid'))
    .required(lazyT('validation.policy.effectRequired')),
  action: yup
    .array()
    .of(yup.string().required(lazyT('validation.policy.actionEmpty')))
    .min(1, lazyT('validation.policy.actionMin'))
    .required(lazyT('validation.policy.actionRequired')),
  resource: yup
    .array()
    .of(yup.string().required(lazyT('validation.policy.resourceEmpty')))
    .min(1, lazyT('validation.policy.resourceMin'))
    .required(lazyT('validation.policy.resourceRequired')),
})

/**
 * Policy document schema
 * Note: version field is not included here as it's synced from the root version field
 */
export const policyDocumentSchema = yup.object({
  statement: yup
    .array()
    .of(policyStatementSchema)
    .min(1, lazyT('validation.policy.statementMin'))
    .required(lazyT('validation.policy.statementRequired')),
})

/**
 * Policy name character set, mirroring the server's `policyNamePattern`
 * (internal/iam/validation_policy.go). Forward and back slashes are part of the
 * server's set — omitting them rejected valid ARN-style names client-side.
 */
const POLICY_NAME_PATTERN = /^[a-z0-9_:/\\-]+$/

/**
 * Policy form validation schema
 *
 * Every rule below mirrors PolicyCreateRequestDTO/PolicyUpdateRequestDTO
 * validation in internal/iam/validation_policy.go. Rules that are stricter than
 * the server reject payloads the API would have accepted; rules that are looser
 * surface as a 422 after submit instead of inline.
 */
export const policySchema = yup.object({
  name: yup
    .string()
    .required(lazyT('validation.policy.nameRequired'))
    .test(minChars(3, lazyT('validation.policy.nameMin', { min: 3 })))
    .test(maxChars(150, lazyT('validation.policy.nameMax', { max: 150 })))
    .matches(
      POLICY_NAME_PATTERN,
      lazyT('validation.policy.namePattern')
    ),
  // Optional server-side (`*string`, Length(0, 500)) and stored as TEXT NOT NULL
  // DEFAULT '' — so an empty description is valid, not a validation failure.
  description: yup
    .string()
    .defined()
    .test(maxChars(500, lazyT('validation.policy.descriptionMax', { max: 500 }))),
  // The server accepts any 1-20 char string, not semver. The backend's own
  // seeder writes "v1" (internal/setup/seeder/013_control_policy.go), which a
  // semver rule rejects — making seeded policies uneditable in the console.
  version: yup
    .string()
    .required(lazyT('validation.policy.versionRequired'))
    .test(maxChars(20, lazyT('validation.policy.versionMax', { max: 20 })))
    // The policies table has CHECK (btrim(version) <> ''), so a whitespace-only
    // version passes `required` here but fails at insert time.
    .matches(/\S/, lazyT('validation.policy.versionRequired')),
  status: yup
    .string()
    .oneOf(['active', 'inactive'], lazyT('validation.policy.statusInvalid'))
    .required(lazyT('validation.policy.statusRequired')),
  document: policyDocumentSchema.required(lazyT('validation.policy.documentRequired')),
})

/**
 * TypeScript type inferred from the schema
 */
export type PolicyFormData = yup.InferType<typeof policySchema>
