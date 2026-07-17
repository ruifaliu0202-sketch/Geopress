import {
  Alert,
  Box,
  Button,
  Chip,
  Divider,
  Drawer,
  FormControl,
  IconButton,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  Tooltip,
  Typography,
} from '@mui/material';
import AssignmentIndOutlinedIcon from '@mui/icons-material/AssignmentIndOutlined';
import CheckCircleOutlineIcon from '@mui/icons-material/CheckCircleOutline';
import CloseIcon from '@mui/icons-material/Close';
import PublishedWithChangesOutlinedIcon from '@mui/icons-material/PublishedWithChangesOutlined';
import TaskAltOutlinedIcon from '@mui/icons-material/TaskAltOutlined';
import type { MatrixAlert, MatrixAlertEvent, WorkspaceMember } from '../../../types';
import { InfoRow } from '../../../components/common';
import { matrixAlertRuleLabel, matrixAlertSeverityColor, matrixAlertSeverityLabel, matrixAlertStatusLabel } from './matrixAlertModel';

export function MatrixAlertDetailDrawer({
  alert,
  events,
  members,
  canMutate,
  loading,
  error,
  onClose,
  onAcknowledge,
  onAssign,
  onResolve,
  onOpenPublishRecovery,
}: {
  alert: MatrixAlert | null;
  events: MatrixAlertEvent[];
  members: WorkspaceMember[];
  canMutate: boolean;
  loading: boolean;
  error: string | null;
  onClose: () => void;
  onAcknowledge: () => void;
  onAssign: (userId: string) => void;
  onResolve: () => void;
  onOpenPublishRecovery: () => void;
}) {
  return (
    <Drawer anchor="right" open={Boolean(alert)} onClose={onClose} PaperProps={{ sx: { width: { xs: '100%', sm: 520 }, maxWidth: '100%' } }}>
      <Stack sx={{ height: '100%' }}>
        <Stack direction="row" justifyContent="space-between" alignItems="center" sx={{ px: 2.5, py: 2 }}>
          <Box sx={{ minWidth: 0 }}>
            <Typography variant="h6" fontWeight={800}>告警详情</Typography>
            <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>{alert?.id ?? '-'}</Typography>
          </Box>
          <Tooltip title="关闭"><IconButton onClick={onClose} aria-label="关闭告警详情"><CloseIcon /></IconButton></Tooltip>
        </Stack>
        <Divider />
        {alert && (
          <Stack spacing={2.5} sx={{ px: 2.5, py: 2, overflowY: 'auto', flex: 1 }}>
            <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
              <Chip label={matrixAlertSeverityLabel(alert.severity)} color={matrixAlertSeverityColor(alert.severity)} />
              <Chip label={matrixAlertStatusLabel(alert.status)} variant="outlined" />
              <Chip label={matrixAlertRuleLabel(alert.ruleType)} variant="outlined" />
            </Stack>
            {error && <Alert severity="warning">{error}</Alert>}
            <Box>
              <Typography fontWeight={800}>{alert.title}</Typography>
              <Typography color="text.secondary" sx={{ mt: 0.5 }}>{alert.message}</Typography>
            </Box>
            <Stack spacing={1}>
              <InfoRow label="账号" value={alert.mediaAccountId || '-'} />
              <InfoRow label="首次发现" value={new Date(alert.firstObservedAt).toLocaleString('zh-CN')} />
              <InfoRow label="最近发现" value={new Date(alert.lastObservedAt).toLocaleString('zh-CN')} />
              <InfoRow label="发生 / 复发" value={`${alert.occurrenceCount} / ${alert.recurrenceCount}`} />
              <InfoRow label="版本" value={String(alert.version)} />
            </Stack>
            <Stack spacing={1}>
              <Typography variant="subtitle2">判断证据</Typography>
              {Object.keys(alert.evidence).length === 0 ? (
                <Typography variant="body2" color="text.secondary">该规则当前没有可展示的观测证据</Typography>
              ) : Object.entries(alert.evidence).map(([key, value]) => (
                <InfoRow key={key} label={key} value={typeof value === 'object' ? JSON.stringify(value) : String(value ?? '-')} />
              ))}
            </Stack>
            {alert.ruleType === 'publish_failed' && (
              <Button startIcon={<PublishedWithChangesOutlinedIcon />} variant="outlined" onClick={onOpenPublishRecovery}>
                查看发布恢复
              </Button>
            )}
            <Divider />
            <Stack spacing={1.25}>
              <Typography variant="subtitle2">处理动作</Typography>
              {!canMutate && <Alert severity="info">仅工作区所有者或管理员可以更新告警。</Alert>}
              <Button startIcon={<TaskAltOutlinedIcon />} onClick={onAcknowledge} disabled={!canMutate || loading || alert.status !== 'open'}>
                确认已知晓
              </Button>
              <FormControl size="small" fullWidth disabled={!canMutate || loading}>
                <InputLabel>负责人</InputLabel>
                <Select label="负责人" value={alert.assigneeUserId || ''} onChange={(event) => onAssign(String(event.target.value))} startAdornment={<AssignmentIndOutlinedIcon fontSize="small" sx={{ mr: 1 }} />}>
                  <MenuItem value="">未分配</MenuItem>
                  {members.map((member) => <MenuItem key={member.userId} value={member.userId}>{member.name || member.email || member.userId}</MenuItem>)}
                </Select>
              </FormControl>
              <Button variant="contained" startIcon={<CheckCircleOutlineIcon />} onClick={onResolve} disabled={!canMutate || loading || alert.status === 'resolved'}>
                标记已解决
              </Button>
            </Stack>
            <Divider />
            <Stack spacing={1.25}>
              <Typography variant="subtitle2">处理记录</Typography>
              {events.length === 0 ? <Typography color="text.secondary">暂无事件记录</Typography> : events.map((event) => (
                <Box key={event.id} sx={{ borderBottom: '1px solid', borderColor: 'divider', pb: 1 }}>
                  <Typography variant="body2" fontWeight={700}>{event.eventType}</Typography>
                  <Typography variant="caption" color="text.secondary">{new Date(event.createdAt).toLocaleString('zh-CN')}</Typography>
                </Box>
              ))}
            </Stack>
          </Stack>
        )}
      </Stack>
    </Drawer>
  );
}
