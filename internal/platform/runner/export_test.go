package runner

// SealedColumnNames is "table.column" of every column ReencryptSecrets knows.
func SealedColumnNames() []string {
	names := make([]string, 0, len(sealedColumns))
	for _, c := range sealedColumns {
		names = append(names, c.table+"."+c.column)
	}
	return names
}
