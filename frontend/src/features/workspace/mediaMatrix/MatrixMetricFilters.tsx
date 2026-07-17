import { FormControl, InputLabel, MenuItem, Select, Stack, ToggleButton, ToggleButtonGroup } from '@mui/material';

export type MatrixMetricFilterOption = { id: string; label: string };

type MatrixMetricFiltersProps = {
  rangeDays: 7 | 30 | 90;
  platformId: string;
  accountId: string;
  contentId: string;
  platforms: MatrixMetricFilterOption[];
  accounts: MatrixMetricFilterOption[];
  contents: MatrixMetricFilterOption[];
  onRangeChange: (value: 7 | 30 | 90) => void;
  onPlatformChange: (value: string) => void;
  onAccountChange: (value: string) => void;
  onContentChange: (value: string) => void;
};

export function MatrixMetricFilters({
  rangeDays,
  platformId,
  accountId,
  contentId,
  platforms,
  accounts,
  contents,
  onRangeChange,
  onPlatformChange,
  onAccountChange,
  onContentChange,
}: MatrixMetricFiltersProps) {
  return (
    <Stack direction={{ xs: 'column', md: 'row' }} spacing={1} alignItems={{ xs: 'stretch', md: 'center' }}>
      <ToggleButtonGroup
        exclusive
        size="small"
        value={rangeDays}
        onChange={(_, value: 7 | 30 | 90 | null) => value && onRangeChange(value)}
        aria-label="指标时间范围"
        sx={{ '& .MuiToggleButton-root': { minWidth: 58 } }}
      >
        <ToggleButton value={7}>7 天</ToggleButton>
        <ToggleButton value={30}>30 天</ToggleButton>
        <ToggleButton value={90}>90 天</ToggleButton>
      </ToggleButtonGroup>
      <FormControl size="small" sx={{ minWidth: { xs: '100%', md: 150 } }}>
        <InputLabel>平台</InputLabel>
        <Select label="平台" value={platformId} onChange={(event) => onPlatformChange(String(event.target.value))}>
          <MenuItem value="">全部平台</MenuItem>
          {platforms.map((option) => <MenuItem key={option.id} value={option.id}>{option.label}</MenuItem>)}
        </Select>
      </FormControl>
      <FormControl size="small" sx={{ minWidth: { xs: '100%', md: 170 } }}>
        <InputLabel>账号</InputLabel>
        <Select label="账号" value={accountId} onChange={(event) => onAccountChange(String(event.target.value))}>
          <MenuItem value="">全部账号</MenuItem>
          {accounts.map((option) => <MenuItem key={option.id} value={option.id}>{option.label}</MenuItem>)}
        </Select>
      </FormControl>
      <FormControl size="small" sx={{ minWidth: { xs: '100%', md: 210 }, flex: { md: 1 } }}>
        <InputLabel>内容</InputLabel>
        <Select label="内容" value={contentId} onChange={(event) => onContentChange(String(event.target.value))}>
          <MenuItem value="">全部内容</MenuItem>
          {contents.map((option) => <MenuItem key={option.id} value={option.id}>{option.label}</MenuItem>)}
        </Select>
      </FormControl>
    </Stack>
  );
}
