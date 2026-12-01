
`ExplorerDates` accepts `compareStartDate` and `compareEndDate` (both or
neither) to compare with exact dates instead of the same number of days just
before. `GetExplorerOverview` also returns the earlier window's audience,
channels, channel trend and landing pages (`previous*` fields), read in the same
single batch call by asking for two named date ranges and splitting the rows on
the `dateRange` column.
