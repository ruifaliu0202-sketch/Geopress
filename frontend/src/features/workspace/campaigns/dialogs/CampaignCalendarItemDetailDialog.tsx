import {
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  Grid,
  Stack,
  Typography,
} from '@mui/material';
import AutoAwesomeOutlinedIcon from '@mui/icons-material/AutoAwesomeOutlined';
import PublishOutlinedIcon from '@mui/icons-material/PublishOutlined';
import { InfoRow } from '../../../../components/common';
import type { CampaignCalendarItem, CampaignTopic, Content, MediaAccount } from '../../../../types';
import { accountName, contentName, formatDate } from '../../../../utils/formatters';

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

type CampaignCalendarItemDetailDialogProps = {
  item: CampaignCalendarItem | null;
  topics: CampaignTopic[];
  contents: Content[];
  mediaAccounts: MediaAccount[];
  open: boolean;
  fullScreen: boolean;
  submitting: boolean;
  hasUsableSelectedCampaign: boolean;
  canGenerateItem: (item: CampaignCalendarItem) => boolean;
  canPublishItem: (item: CampaignCalendarItem) => boolean;
  onClose: () => void;
  onGenerate: (item: CampaignCalendarItem) => void;
  onCreatePublishLink: (item: CampaignCalendarItem) => void;
};

function topicTitle(topics: CampaignTopic[], topicId: string) {
  return topics.find((topic) => topic.id === topicId)?.title ?? (topicId || '-');
}

function metadataText(value: Record<string, unknown>) {
  const text = JSON.stringify(value ?? {}, null, 2);
  return text === '{}' ? '-' : text;
}

export function CampaignCalendarItemDetailDialog({
  item,
  topics,
  contents,
  mediaAccounts,
  open,
  fullScreen,
  submitting,
  hasUsableSelectedCampaign,
  canGenerateItem,
  canPublishItem,
  onClose,
  onGenerate,
  onCreatePublishLink,
}: CampaignCalendarItemDetailDialogProps) {
  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="md" fullScreen={fullScreen}>
      <DialogTitle>排期详情</DialogTitle>
      <DialogContent>
        {item && (
          <Stack spacing={2} sx={{ pt: 1 }}>
            <Box>
              <Typography fontWeight={800} sx={wrappingTextSx}>
                {item.title}
              </Typography>
              <Typography color="text.secondary" sx={secondaryTextSx}>
                {item.brief || item.contentType}
              </Typography>
            </Box>
            <Grid container spacing={1.5}>
              <Grid size={{ xs: 12, md: 6 }}>
                <InfoRow label="选题" value={topicTitle(topics, item.topicId)} />
                <InfoRow label="内容" value={item.contentId ? contentName(contents, item.contentId) : '-'} />
                <InfoRow label="账号" value={accountName(mediaAccounts, item.mediaAccountId)} />
                <InfoRow label="渠道" value={item.channel || '-'} />
              </Grid>
              <Grid size={{ xs: 12, md: 6 }}>
                <InfoRow label="状态" value={item.status} />
                <InfoRow label="审核" value={item.approvalRequired ? item.approvalStatus || 'pending' : '无需审核'} />
                <InfoRow label="发布计划" value={item.publishScheduleId || '-'} />
                <InfoRow label="发布任务" value={item.publishJobId || '-'} />
              </Grid>
            </Grid>
            <Divider />
            <InfoRow label="开始" value={item.publishWindowStartAt ? formatDate(item.publishWindowStartAt) : '-'} />
            <InfoRow label="结束" value={item.publishWindowEndAt ? formatDate(item.publishWindowEndAt) : '-'} />
            <Box>
              <Typography fontWeight={700}>元数据</Typography>
              <Box component="pre" sx={{ m: 0, mt: 1, p: 1.5, bgcolor: 'action.hover', borderRadius: 1, overflowX: 'auto', fontSize: 12 }}>
                {metadataText(item.metadata)}
              </Box>
            </Box>
          </Stack>
        )}
      </DialogContent>
      <DialogActions>
        {item && (
          <>
            <Button
              startIcon={<AutoAwesomeOutlinedIcon />}
              onClick={() => onGenerate(item)}
              disabled={submitting || !hasUsableSelectedCampaign || !canGenerateItem(item)}
            >
              AI生成
            </Button>
            <Button
              startIcon={<PublishOutlinedIcon />}
              onClick={() => onCreatePublishLink(item)}
              disabled={submitting || !hasUsableSelectedCampaign || !canPublishItem(item)}
            >
              创建发布计划
            </Button>
          </>
        )}
        <Button onClick={onClose}>关闭</Button>
      </DialogActions>
    </Dialog>
  );
}
