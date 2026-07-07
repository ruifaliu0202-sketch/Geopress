import {
  Alert,
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  TextField,
  Typography,
} from '@mui/material';
import PublishOutlinedIcon from '@mui/icons-material/PublishOutlined';
import type { CampaignCalendarItem, Content, MediaAccount, PublishScheduleFrequency } from '../../../../types';
import { contentName } from '../../../../utils/formatters';

const wrappingTextSx = {
  minWidth: 0,
  overflowWrap: 'anywhere',
};

const secondaryTextSx = {
  ...wrappingTextSx,
  display: '-webkit-box',
  WebkitBoxOrient: 'vertical',
  WebkitLineClamp: 2,
  overflow: 'hidden',
} as const;

export type CampaignPublishLinkFormState = {
  name: string;
  mediaAccountId: string;
  frequency: PublishScheduleFrequency;
  nextRunAt: string;
  operatorNotes: string;
};

type CampaignPublishLinkDialogProps = {
  item: CampaignCalendarItem | null;
  contents: Content[];
  accountOptions: MediaAccount[];
  form: CampaignPublishLinkFormState;
  error: string | null;
  fullScreen: boolean;
  submitting: boolean;
  canPublishItem: (item: CampaignCalendarItem) => boolean;
  onClose: () => void;
  onSubmit: () => void;
  onFormChange: (form: CampaignPublishLinkFormState) => void;
  onClearError: () => void;
};

function EmptyText({ children }: { children: string }) {
  return (
    <Box
      sx={{
        minHeight: 72,
        display: 'flex',
        alignItems: 'center',
        border: '1px dashed',
        borderColor: 'divider',
        borderRadius: 1,
        bgcolor: 'action.hover',
        px: 2,
        py: 1.5,
        width: '100%',
        boxSizing: 'border-box',
      }}
    >
      <Typography color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
        {children}
      </Typography>
    </Box>
  );
}

export function CampaignPublishLinkDialog({
  item,
  contents,
  accountOptions,
  form,
  error,
  fullScreen,
  submitting,
  canPublishItem,
  onClose,
  onSubmit,
  onFormChange,
  onClearError,
}: CampaignPublishLinkDialogProps) {
  const selectedAccountId = item?.mediaAccountId || form.mediaAccountId;

  const updateForm = (patch: Partial<CampaignPublishLinkFormState>) => {
    onClearError();
    onFormChange({ ...form, ...patch });
  };

  return (
    <Dialog open={Boolean(item)} onClose={() => !submitting && onClose()} fullWidth maxWidth="sm" fullScreen={fullScreen}>
      <DialogTitle>创建发布计划</DialogTitle>
      <DialogContent>
        <Stack spacing={2} sx={{ pt: 1 }}>
          {item && (
            <Box>
              <Typography fontWeight={700} sx={wrappingTextSx}>
                {item.title}
              </Typography>
              <Typography variant="body2" color="text.secondary" sx={secondaryTextSx}>
                {item.contentId ? contentName(contents, item.contentId) : '缺少内容'}
              </Typography>
            </Box>
          )}
          {error && <Alert severity="error">{error}</Alert>}
          <TextField
            size="small"
            label="计划名称"
            value={form.name}
            onChange={(event) => updateForm({ name: event.target.value })}
            disabled={submitting}
          />
          <FormControl size="small" fullWidth disabled={submitting || Boolean(item?.mediaAccountId) || accountOptions.length === 0}>
            <InputLabel>媒体账号</InputLabel>
            <Select label="媒体账号" value={selectedAccountId} onChange={(event) => updateForm({ mediaAccountId: String(event.target.value) })}>
              {accountOptions.map((account) => (
                <MenuItem key={account.id} value={account.id}>
                  {account.name}
                </MenuItem>
              ))}
            </Select>
          </FormControl>
          {accountOptions.length === 0 && <EmptyText>当前战役没有可用媒体账号</EmptyText>}
          <FormControl size="small" fullWidth disabled={submitting}>
            <InputLabel>频率</InputLabel>
            <Select
              label="频率"
              value={form.frequency}
              onChange={(event) => updateForm({ frequency: event.target.value as PublishScheduleFrequency })}
            >
              <MenuItem value="once">一次</MenuItem>
              <MenuItem value="daily">每天</MenuItem>
              <MenuItem value="weekly">每周</MenuItem>
              <MenuItem value="monthly">每月</MenuItem>
            </Select>
          </FormControl>
          <TextField
            size="small"
            label="计划发布时间"
            type="datetime-local"
            value={form.nextRunAt}
            onChange={(event) => updateForm({ nextRunAt: event.target.value })}
            InputLabelProps={{ shrink: true }}
            disabled={submitting}
          />
          <TextField
            size="small"
            label="操作备注"
            value={form.operatorNotes}
            onChange={(event) => updateForm({ operatorNotes: event.target.value })}
            multiline
            minRows={2}
            disabled={submitting}
          />
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={submitting}>
          取消
        </Button>
        <Button
          startIcon={<PublishOutlinedIcon />}
          variant="contained"
          onClick={onSubmit}
          disabled={
            submitting ||
            !item ||
            !canPublishItem(item) ||
            !(item.mediaAccountId || form.mediaAccountId) ||
            !form.nextRunAt
          }
        >
          {submitting ? '创建中' : '确认创建'}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
