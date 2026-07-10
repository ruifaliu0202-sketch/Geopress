import { useEffect, useMemo, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  IconButton,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  Tooltip,
  Typography,
} from '@mui/material';
import AddIcon from '@mui/icons-material/Add';
import AutoAwesomeOutlinedIcon from '@mui/icons-material/AutoAwesomeOutlined';
import DeleteOutlineIcon from '@mui/icons-material/DeleteOutline';
import { useTheme } from '@mui/material/styles';
import type { ContentVariantTarget, WorkspaceData } from '../../types';
import { mediaAccountStatusLabel, platformName } from '../../utils/formatters';
import { platformContentFormatOptions } from './contentFormatModel';

type TargetRow = ContentVariantTarget & { rowId: number };

export function ContentVariantTargetDialog({
  open,
  data,
  submitting,
  error,
  onClose,
  onSubmit,
}: {
  open: boolean;
  data: WorkspaceData;
  submitting: boolean;
  error: string | null;
  onClose: () => void;
  onSubmit: (targets: ContentVariantTarget[]) => void;
}) {
  const theme = useTheme();
  const [targets, setTargets] = useState<TargetRow[]>([]);
  const [nextRowId, setNextRowId] = useState(1);
  const platforms = useMemo(() => data.mediaPlatforms.filter((platform) => platform.enabled), [data.mediaPlatforms]);

  useEffect(() => {
    if (!open) {
      return;
    }
    setTargets([createTargetRow(data, 0)]);
    setNextRowId(1);
  }, [data, open]);

  const duplicateTargetCount = targets.length - new Set(targets.map(targetKey)).size;
  const incomplete = targets.some((target) => !target.platformId || !target.publishFormatId);
  const canSubmit = targets.length > 0 && platforms.length > 0 && !incomplete && duplicateTargetCount === 0 && !submitting;

  const updateTarget = (rowId: number, patch: Partial<ContentVariantTarget>) => {
    setTargets((current) => current.map((target) => (target.rowId === rowId ? { ...target, ...patch } : target)));
  };

  const changePlatform = (rowId: number, platformId: string) => {
    const platform = data.mediaPlatforms.find((item) => item.id === platformId);
    const format = platformContentFormatOptions(platform)[0];
    const account = data.mediaAccounts.find((item) => item.platformId === platformId && item.status === 'connected');
    updateTarget(rowId, {
      platformId,
      publishFormatId: format?.publishFormatId ?? '',
      mediaAccountId: account?.id,
    });
  };

  const addTarget = () => {
    setTargets((current) => [...current, createTargetRow(data, nextRowId)]);
    setNextRowId((current) => current + 1);
  };

  return (
    <Dialog
      open={open}
      onClose={submitting ? undefined : onClose}
      fullWidth
      maxWidth="md"
      style={{ zIndex: theme.zIndex.modal + 3 }}
    >
      <DialogTitle>
        <Stack direction="row" spacing={1} alignItems="center">
          <AutoAwesomeOutlinedIcon color="primary" />
          <Typography component="span" variant="h6" fontWeight={800}>
            生成渠道变体
          </Typography>
        </Stack>
      </DialogTitle>
      <DialogContent>
        <Stack spacing={1.5} sx={{ pt: 0.5 }}>
          {platforms.length === 0 && <Alert severity="warning">当前工作区没有已启用的媒体平台。</Alert>}
          {duplicateTargetCount > 0 && <Alert severity="warning">请移除重复的平台、格式和账号组合。</Alert>}
          {error && <Alert severity="error">{error}</Alert>}
          {targets.map((target, index) => {
            const platform = data.mediaPlatforms.find((item) => item.id === target.platformId);
            const formats = platformContentFormatOptions(platform);
            const selectedFormat = formats.find((item) => item.publishFormatId === target.publishFormatId);
            const accounts = data.mediaAccounts.filter((account) => account.platformId === target.platformId);
            const capabilityLabel = selectedFormat?.capabilityFormat === 'image'
              ? '需图片 / 人工发布'
              : selectedFormat?.publishingCapability === 'automatic'
                ? '支持自动发布'
                : '需人工发布';
            const capabilityColor = selectedFormat?.publishingCapability === 'automatic' && selectedFormat.capabilityFormat !== 'image'
              ? 'success'
              : 'warning';

            return (
              <Box
                key={target.rowId}
                sx={{
                  border: '1px solid',
                  borderColor: 'divider',
                  borderRadius: 1,
                  p: 1.5,
                  minWidth: 0,
                }}
              >
                <Stack spacing={1.25}>
                  <Stack direction="row" alignItems="center" justifyContent="space-between" spacing={1}>
                    <Stack direction="row" alignItems="center" spacing={0.75} sx={{ minWidth: 0 }}>
                      <Typography fontWeight={800}>目标 {index + 1}</Typography>
                      {selectedFormat && <Chip size="small" color={capabilityColor} variant="outlined" label={capabilityLabel} />}
                    </Stack>
                    <Tooltip title="移除目标">
                      <span>
                        <IconButton
                          size="small"
                          aria-label={`移除目标 ${index + 1}`}
                          onClick={() => setTargets((current) => current.filter((item) => item.rowId !== target.rowId))}
                          disabled={targets.length === 1 || submitting}
                        >
                          <DeleteOutlineIcon fontSize="small" />
                        </IconButton>
                      </span>
                    </Tooltip>
                  </Stack>
                  <Box
                    sx={{
                      display: 'grid',
                      gridTemplateColumns: { xs: 'minmax(0, 1fr)', md: 'repeat(3, minmax(0, 1fr))' },
                      gap: 1.25,
                    }}
                  >
                    <FormControl size="small" fullWidth>
                      <InputLabel>平台</InputLabel>
                      <Select
                        label="平台"
                        value={target.platformId}
                        onChange={(event) => changePlatform(target.rowId, event.target.value)}
                        disabled={submitting}
                      >
                        {platforms.map((item) => (
                          <MenuItem key={item.id} value={item.id}>
                            {item.name}
                          </MenuItem>
                        ))}
                      </Select>
                    </FormControl>
                    <FormControl size="small" fullWidth>
                      <InputLabel>内容格式</InputLabel>
                      <Select
                        label="内容格式"
                        value={target.publishFormatId}
                        onChange={(event) => updateTarget(target.rowId, { publishFormatId: event.target.value })}
                        disabled={submitting || formats.length === 0}
                      >
                        {formats.map((format) => (
                          <MenuItem key={format.id} value={format.publishFormatId}>
                            {format.label}
                          </MenuItem>
                        ))}
                      </Select>
                    </FormControl>
                    <FormControl size="small" fullWidth>
                      <InputLabel>媒体账号（可选）</InputLabel>
                      <Select
                        label="媒体账号（可选）"
                        value={target.mediaAccountId ?? ''}
                        onChange={(event) => updateTarget(target.rowId, { mediaAccountId: event.target.value || undefined })}
                        disabled={submitting}
                      >
                        <MenuItem value="">不绑定账号</MenuItem>
                        {accounts.map((account) => (
                          <MenuItem key={account.id} value={account.id}>
                            {account.name} / {mediaAccountStatusLabel(account.status)}
                          </MenuItem>
                        ))}
                      </Select>
                    </FormControl>
                  </Box>
                  {selectedFormat && (
                    <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
                      {platformName(data.mediaPlatforms, target.platformId)} · {selectedFormat.description}
                    </Typography>
                  )}
                </Stack>
              </Box>
            );
          })}
          <Button
            variant="outlined"
            startIcon={<AddIcon />}
            onClick={addTarget}
            disabled={submitting || targets.length >= 12 || platforms.length === 0}
            sx={{ alignSelf: 'flex-start' }}
          >
            添加目标
          </Button>
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={submitting}>取消</Button>
        <Button
          variant="contained"
          startIcon={<AutoAwesomeOutlinedIcon />}
          disabled={!canSubmit}
          onClick={() => onSubmit(targets.map(toContentVariantTarget))}
        >
          {submitting ? '生成中' : `生成 ${targets.length} 个变体`}
        </Button>
      </DialogActions>
    </Dialog>
  );
}

function createTargetRow(data: WorkspaceData, rowId: number): TargetRow {
  const connectedAccount = data.mediaAccounts.find((account) => account.status === 'connected');
  const platform = data.mediaPlatforms.find((item) => item.id === connectedAccount?.platformId && item.enabled)
    ?? data.mediaPlatforms.find((item) => item.enabled);
  const format = platformContentFormatOptions(platform)[0];
  const account = data.mediaAccounts.find((item) => item.platformId === platform?.id && item.status === 'connected');
  return {
    rowId,
    platformId: platform?.id ?? '',
    publishFormatId: format?.publishFormatId ?? '',
    mediaAccountId: account?.id,
  };
}

function targetKey(target: ContentVariantTarget) {
  return [target.platformId, target.publishFormatId, target.mediaAccountId ?? ''].join('\u0000');
}

function toContentVariantTarget(target: TargetRow): ContentVariantTarget {
  return {
    platformId: target.platformId,
    publishFormatId: target.publishFormatId,
    ...(target.mediaAccountId ? { mediaAccountId: target.mediaAccountId } : {}),
  };
}
