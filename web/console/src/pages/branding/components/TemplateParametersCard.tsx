import { useTranslation } from "react-i18next"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"

interface TemplateParametersCardProps {
  description: string
  parametersDoc?: string | null
}

export function TemplateParametersCard({ description, parametersDoc }: TemplateParametersCardProps) {
  const { t } = useTranslation()
  const rows = parseParameterRows(parametersDoc)

  if (rows.length === 0) return null

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("branding.parameters.title")}</CardTitle>
        <CardDescription>{description}</CardDescription>
      </CardHeader>
      <CardContent>
        <div data-md-table-shell className="overflow-hidden rounded-md border">
          <Table>
            <TableHeader className="[&_tr]:border-b [&_tr]:bg-muted">
              <TableRow>
                <TableHead className="h-9 text-xs">{t("branding.parameters.parameter")}</TableHead>
                <TableHead className="h-9 text-xs">{t("branding.parameters.description")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((row) => (
                <TableRow key={row.parameter}>
                  <TableCell className="whitespace-normal font-mono text-xs [overflow-wrap:anywhere]">{row.parameter}</TableCell>
                  <TableCell className="whitespace-normal text-muted-foreground">{row.description}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      </CardContent>
    </Card>
  )
}

function parseParameterRows(parametersDoc?: string | null) {
  if (!parametersDoc) return []

  return parametersDoc
    .split("\n")
    .filter((line) => line.startsWith("|") && !line.includes("---"))
    .slice(1)
    .map((line) => line.split("|").map((cell) => cell.trim()).filter(Boolean))
    .filter((cells) => cells.length >= 2)
    .map(([parameter, description]) => ({
      parameter: parameter.replace(/`/g, ""),
      description,
    }))
}
