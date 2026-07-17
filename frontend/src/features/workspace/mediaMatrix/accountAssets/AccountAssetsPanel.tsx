import { useEffect, useState } from 'react';
import {
  Alert,
  Button,
  Checkbox,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  TableContainer,
  TextField,
  Typography,
} from '@mui/material';
import EditOutlinedIcon from '@mui/icons-material/EditOutlined';
import GroupWorkOutlinedIcon from '@mui/icons-material/GroupWorkOutlined';
import PauseCircleOutlineIcon from '@mui/icons-material/PauseCircleOutline';
import PlayCircleOutlineIcon from '@mui/icons-material/PlayCircleOutline';
import SyncOutlinedIcon from '@mui/icons-material/SyncOutlined';
import {
  executeMediaAccountBulkOperation,
  fetchMediaAccountOperationAccounts,
  fetchMediaAccountOperationAudit,
  fetchMediaAccountWorkspaceMembers,
  patchMediaAccountProfile,
} from '../../../../api';
import type {
  MediaAccount,
  MediaAccountBulkAction,
  MediaAccountBulkOperationPayload,
  MediaAccountOperationAudit,
  PatchMediaAccountProfilePayload,
  WorkspaceMember,
} from '../../../../types';

export type AccountAssetsPanelProps = {
  token: string;
  workspaceId: string;
  accounts: MediaAccount[];
  currentUserId: string;
  onAccountsChange?: (accounts: MediaAccount[]) => void;
};

function idempotencyKey(action: string) {
  return `matrix-${action}-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
}

function auditsForAccounts(items: MediaAccountOperationAudit[], accounts: MediaAccount[]) {
  const accountIds = new Set(accounts.map((account) => account.id));
  return items.filter((audit) => accountIds.has(audit.resourceId));
}

export function AccountAssetsPanel({ token, workspaceId, accounts, currentUserId, onAccountsChange }: AccountAssetsPanelProps) {
  const [operationAccounts, setOperationAccounts] = useState(accounts);
  const [members, setMembers] = useState<WorkspaceMember[]>([]);
  const [audits, setAudits] = useState<MediaAccountOperationAudit[]>([]);
  const [selected, setSelected] = useState<string[]>([]);
  const [group, setGroup] = useState('');
  const [responsibleUserId, setResponsibleUserId] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [editing, setEditing] = useState<MediaAccount | null>(null);
  const [profile, setProfile] = useState<PatchMediaAccountProfilePayload>({ version: 0 });

  useEffect(() => {
    let active = true;
    setSelected([]);
    const allowedAccountIds = new Set(accounts.map((account) => account.id));
    void Promise.all([
      fetchMediaAccountWorkspaceMembers(token, workspaceId),
      fetchMediaAccountOperationAccounts(token, workspaceId),
      fetchMediaAccountOperationAudit(token, workspaceId, 20),
    ]).then(([memberItems, accountItems, auditItems]) => {
      if (!active) return;
      setMembers(memberItems);
      setOperationAccounts(accountItems.filter((account) => allowedAccountIds.has(account.id)));
      setAudits(auditsForAccounts(auditItems, accountItems.filter((account) => allowedAccountIds.has(account.id))));
    }).catch(() => {
      if (active) setOperationAccounts(accounts);
    });
    return () => {
      active = false;
    };
  }, [accounts, token, workspaceId]);

  const selectedAccounts = operationAccounts.filter((account) => selected.includes(account.id));
  const allSelected = operationAccounts.length > 0 && selectedAccounts.length === operationAccounts.length;
  const memberName = (userId: string) => members.find((member) => member.userId === userId)?.name || userId || '-';
  const groupOptions = Array.from(new Set(operationAccounts.map((account) => account.accountGroup).filter(Boolean))).sort();
  const currentRole = members.find((member) => member.userId === currentUserId)?.role || '';
  const canConfigure = currentRole === 'owner' || currentRole === 'admin';
  const canRequestSync = canConfigure || currentRole === 'editor';

  const runBulk = async (action: MediaAccountBulkAction, values: Partial<MediaAccountBulkOperationPayload> = {}) => {
    if (selectedAccounts.length === 0) return;
    setBusy(true);
    setError('');
    try {
      const payload: MediaAccountBulkOperationPayload = {
        action,
        targets: selectedAccounts.map((account) => ({ accountId: account.id, version: account.topologyVersion || 1 })),
        ...values,
      };
      const response = await executeMediaAccountBulkOperation(
        token,
        workspaceId,
        payload,
        idempotencyKey(action),
      );
      if (response.accounts?.length) {
        setOperationAccounts((current) => current.map((account) => response.accounts.find((updated) => updated.id === account.id) || account));
        onAccountsChange?.(response.accounts);
      }
      setAudits(auditsForAccounts(await fetchMediaAccountOperationAudit(token, workspaceId, 20), operationAccounts));
      setSelected([]);
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : '批量操作失败');
    } finally {
      setBusy(false);
    }
  };

  const openEdit = (account: MediaAccount) => {
    setEditing(account);
    setProfile({
      version: account.topologyVersion || 1,
      parentAccountId: account.parentAccountId,
      accountGroup: account.accountGroup,
      operatingRole: account.operatingRole,
      brand: account.brand,
      businessLine: account.businessLine,
      region: account.region,
      store: account.store,
      responsibleUserId: account.responsibleUserId,
    });
  };

  const saveProfile = async () => {
    if (!editing) return;
    setBusy(true);
    setError('');
    try {
      const response = await patchMediaAccountProfile(token, workspaceId, editing.id, profile);
      setOperationAccounts((current) => current.map((account) => (account.id === response.account.id ? response.account : account)));
      onAccountsChange?.(operationAccounts.map((account) => (account.id === response.account.id ? response.account : account)));
      setAudits(auditsForAccounts(await fetchMediaAccountOperationAudit(token, workspaceId, 20), operationAccounts));
      setEditing(null);
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : '账号档案保存失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Stack spacing={1.5}>
      {error && <Alert severity="warning">{error}</Alert>}
      <Stack direction={{ xs: 'column', md: 'row' }} spacing={1} alignItems={{ xs: 'stretch', md: 'center' }} flexWrap="wrap" useFlexGap>
        <Typography variant="subtitle1" fontWeight={800} sx={{ flex: 1 }}>
          账号资产组织
        </Typography>
        <Typography variant="body2" color="text.secondary">
          {selectedAccounts.length > 0 ? `已选 ${selectedAccounts.length} 个账号` : '选择账号后执行批量运营动作'}
        </Typography>
        <TextField size="small" label="目标分组" value={group} onChange={(event) => setGroup(event.target.value)} sx={{ minWidth: 130 }} />
        <Button size="small" startIcon={<GroupWorkOutlinedIcon />} onClick={() => void runBulk('assign_group', { group })} disabled={busy || !canConfigure || !group || selectedAccounts.length === 0}>
          批量分组
        </Button>
        <FormControl size="small" sx={{ minWidth: 145 }}>
          <InputLabel>负责人</InputLabel>
          <Select label="负责人" value={responsibleUserId} onChange={(event) => setResponsibleUserId(String(event.target.value))}>
            <MenuItem value="">未选择</MenuItem>
            {members.map((member) => <MenuItem key={member.userId} value={member.userId}>{member.name || member.email || member.userId}</MenuItem>)}
          </Select>
        </FormControl>
        <Button size="small" onClick={() => void runBulk('assign_responsible', { responsibleUserId })} disabled={busy || !canConfigure || !responsibleUserId || selectedAccounts.length === 0}>
          分配负责人
        </Button>
        <Button size="small" startIcon={<PlayCircleOutlineIcon />} onClick={() => void runBulk('set_sync_enabled', { syncEnabled: true })} disabled={busy || !canConfigure || selectedAccounts.length === 0}>
          启用同步
        </Button>
        <Button size="small" startIcon={<PauseCircleOutlineIcon />} onClick={() => void runBulk('set_sync_enabled', { syncEnabled: false })} disabled={busy || !canConfigure || selectedAccounts.length === 0}>
          暂停同步
        </Button>
        <Button size="small" startIcon={<SyncOutlinedIcon />} onClick={() => void runBulk('request_sync', { syncType: 'full' })} disabled={busy || !canRequestSync || selectedAccounts.length === 0}>
          批量同步
        </Button>
      </Stack>
      <TableContainer sx={{ overflowX: 'auto' }}>
      <Table size="small" sx={{ minWidth: 980 }}>
        <TableHead>
          <TableRow>
            <TableCell padding="checkbox"><Checkbox checked={allSelected} indeterminate={selected.length > 0 && !allSelected} onChange={(event) => setSelected(event.target.checked ? operationAccounts.map((account) => account.id) : [])} /></TableCell>
            <TableCell>账号</TableCell>
            <TableCell>拓扑 / 分组</TableCell>
            <TableCell>品牌 / 业务线</TableCell>
            <TableCell>区域 / 门店</TableCell>
            <TableCell>负责人</TableCell>
            <TableCell>版本</TableCell>
            <TableCell align="right">操作</TableCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {operationAccounts.map((account) => (
            <TableRow key={account.id} hover>
              <TableCell padding="checkbox"><Checkbox checked={selected.includes(account.id)} onChange={(event) => setSelected((current) => event.target.checked ? [...current, account.id] : current.filter((id) => id !== account.id))} /></TableCell>
              <TableCell><Typography fontWeight={700}>{account.name}</Typography><Typography variant="caption" color="text.secondary">{account.externalId || account.id}</Typography></TableCell>
              <TableCell>{account.parentAccountId || '-'}<br /><Typography variant="caption" color="text.secondary">{account.accountGroup || '未分组'} / {account.operatingRole || '未设角色'}</Typography></TableCell>
              <TableCell>{account.brand || '-'} / {account.businessLine || '-'}</TableCell>
              <TableCell>{account.region || '-'} / {account.store || '-'}</TableCell>
              <TableCell>{memberName(account.responsibleUserId)}</TableCell>
              <TableCell>{account.topologyVersion || 1}</TableCell>
              <TableCell align="right"><Button size="small" startIcon={<EditOutlinedIcon />} onClick={() => openEdit(account)} disabled={!canConfigure}>编辑</Button></TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      </TableContainer>
      {groupOptions.length > 0 && <Typography variant="caption" color="text.secondary">已有分组：{groupOptions.join('、')}</Typography>}
      <Typography variant="subtitle2" fontWeight={800}>最近操作审计</Typography>
      {audits.length === 0 ? (
        <Typography variant="body2" color="text.secondary">暂无账号资产操作记录</Typography>
      ) : (
        <Stack spacing={0.75}>
          {audits.slice(0, 6).map((audit) => (
            <Stack key={audit.id} direction={{ xs: 'column', sm: 'row' }} spacing={1} justifyContent="space-between">
              <Typography variant="body2">{audit.action} · {operationAccounts.find((account) => account.id === audit.resourceId)?.name || audit.resourceId}</Typography>
              <Typography variant="caption" color="text.secondary">{new Date(audit.createdAt).toLocaleString('zh-CN')}</Typography>
            </Stack>
          ))}
        </Stack>
      )}
      <Dialog open={Boolean(editing)} onClose={() => !busy && setEditing(null)} fullWidth maxWidth="sm">
        <DialogTitle>编辑账号资产关系</DialogTitle>
        <DialogContent>
          <Stack spacing={1.5} sx={{ pt: 1 }}>
            <FormControl fullWidth>
              <InputLabel>父账号</InputLabel>
              <Select label="父账号" value={profile.parentAccountId || ''} onChange={(event) => setProfile((current) => ({ ...current, parentAccountId: String(event.target.value) }))}>
                <MenuItem value="">无父账号</MenuItem>
                {operationAccounts.filter((account) => account.id !== editing?.id).map((account) => <MenuItem key={account.id} value={account.id}>{account.name}</MenuItem>)}
              </Select>
            </FormControl>
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.5}>
              <TextField label="分组" value={profile.accountGroup || ''} onChange={(event) => setProfile((current) => ({ ...current, accountGroup: event.target.value }))} fullWidth />
              <TextField label="角色" value={profile.operatingRole || ''} onChange={(event) => setProfile((current) => ({ ...current, operatingRole: event.target.value }))} fullWidth />
            </Stack>
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.5}>
              <TextField label="品牌" value={profile.brand || ''} onChange={(event) => setProfile((current) => ({ ...current, brand: event.target.value }))} fullWidth />
              <TextField label="业务线" value={profile.businessLine || ''} onChange={(event) => setProfile((current) => ({ ...current, businessLine: event.target.value }))} fullWidth />
            </Stack>
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.5}>
              <TextField label="区域" value={profile.region || ''} onChange={(event) => setProfile((current) => ({ ...current, region: event.target.value }))} fullWidth />
              <TextField label="门店" value={profile.store || ''} onChange={(event) => setProfile((current) => ({ ...current, store: event.target.value }))} fullWidth />
            </Stack>
            <FormControl fullWidth>
              <InputLabel>负责人</InputLabel>
              <Select label="负责人" value={profile.responsibleUserId || ''} onChange={(event) => setProfile((current) => ({ ...current, responsibleUserId: String(event.target.value) }))}>
                <MenuItem value="">未分配</MenuItem>
                {members.map((member) => <MenuItem key={member.userId} value={member.userId}>{member.name || member.email || member.userId}</MenuItem>)}
              </Select>
            </FormControl>
          </Stack>
        </DialogContent>
        <DialogActions><Button onClick={() => setEditing(null)} disabled={busy}>取消</Button><Button variant="contained" onClick={() => void saveProfile()} disabled={busy}>保存</Button></DialogActions>
      </Dialog>
    </Stack>
  );
}
