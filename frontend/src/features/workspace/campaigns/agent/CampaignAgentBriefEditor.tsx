import { Box, Button, Stack, TextField, Typography } from '@mui/material';
import type { CampaignAgentBriefFormState } from './model';

type CampaignAgentBriefEditorProps = {
  value: CampaignAgentBriefFormState;
  onChange: (value: CampaignAgentBriefFormState) => void;
  disabled: boolean;
};

export function CampaignAgentBriefEditor({ value, onChange, disabled }: CampaignAgentBriefEditorProps) {
  const updateField = (field: keyof CampaignAgentBriefFormState, fieldValue: string) => {
    onChange({ ...value, [field]: fieldValue });
  };

  return (
    <Stack spacing={1.5}>
      <CampaignAgentBriefField
        label="目标"
        value={value.objective}
        onChange={(fieldValue) => updateField('objective', fieldValue)}
        disabled={disabled}
        minRows={2}
      />
      <CampaignAgentBriefField
        label="目标受众"
        value={value.targetAudiences}
        onChange={(fieldValue) => updateField('targetAudiences', fieldValue)}
        disabled={disabled}
      />
      <CampaignAgentBriefField
        label="产品/服务"
        value={value.products}
        onChange={(fieldValue) => updateField('products', fieldValue)}
        disabled={disabled}
      />
      <CampaignAgentBriefField
        label="周期"
        value={value.period}
        onChange={(fieldValue) => updateField('period', fieldValue)}
        disabled={disabled}
        minRows={1}
      />
      <CampaignAgentBriefField
        label="成功指标"
        value={value.successMetrics}
        onChange={(fieldValue) => updateField('successMetrics', fieldValue)}
        disabled={disabled}
      />
    </Stack>
  );
}

function CampaignAgentBriefField({
  label,
  value,
  onChange,
  disabled,
  minRows = 2,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  disabled: boolean;
  minRows?: number;
}) {
  return (
    <Box sx={{ border: '1px solid', borderColor: 'divider', borderRadius: 1, p: 1.25 }}>
      <Stack spacing={1}>
        <Stack direction="row" spacing={1} alignItems="center" justifyContent="space-between">
          <Typography variant="subtitle2" fontWeight={800}>
            {label}
          </Typography>
          <Button size="small" color="inherit" onClick={() => onChange('')} disabled={disabled || !value.trim()}>
            清空
          </Button>
        </Stack>
        <TextField
          size="small"
          value={value}
          onChange={(event) => onChange(event.target.value)}
          multiline
          minRows={minRows}
          disabled={disabled}
          placeholder={minRows > 1 ? '每行一项' : undefined}
        />
      </Stack>
    </Box>
  );
}
