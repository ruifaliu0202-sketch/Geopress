import { useState } from 'react';
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, FormControl, InputLabel, MenuItem, Select, Stack, TextField } from '@mui/material';
import type { MediaAccount } from '../../../../types';
import { importEngagementEvidence } from './api';

export function EngagementImportDialog({ open, token, workspaceId, accounts, onClose, onImported }: {
  open: boolean; token: string; workspaceId: string; accounts: MediaAccount[]; onClose: () => void; onImported: () => void;
}) {
  const [accountId, setAccountId] = useState('');
  const [raw, setRaw] = useState('[]');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async () => {
    setLoading(true); setError(null);
    try {
      const conversations = JSON.parse(raw) as Array<Record<string, unknown>>;
      if (!accountId || !Array.isArray(conversations) || conversations.length === 0) throw new Error('请选择账号并提供会话数组');
      const bytes = new TextEncoder().encode(raw);
      const digest = Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', bytes))).map((value) => value.toString(16).padStart(2, '0')).join('');
      await importEngagementEvidence(token, workspaceId, { mediaAccountId: accountId, sourceDigest: `sha256:${digest}`, conversations });
      onImported(); onClose(); setRaw('[]');
    } catch (err) {
      setError(err instanceof Error ? err.message : '导入失败');
    } finally { setLoading(false); }
  };

  return <Dialog open={open} onClose={onClose} fullWidth maxWidth="md">
    <DialogTitle>导入互动记录</DialogTitle>
    <DialogContent><Stack spacing={2} sx={{ pt: 1 }}>
      {error && <Alert severity="warning">{error}</Alert>}
      <FormControl size="small" fullWidth><InputLabel>媒体账号</InputLabel><Select label="媒体账号" value={accountId} onChange={(event) => setAccountId(String(event.target.value))}>
        {accounts.map((account) => <MenuItem key={account.id} value={account.id}>{account.name}</MenuItem>)}
      </Select></FormControl>
      <TextField label="会话 JSON" value={raw} onChange={(event) => setRaw(event.target.value)} multiline minRows={12} inputProps={{ spellCheck: false }} />
    </Stack></DialogContent>
    <DialogActions><Button onClick={onClose}>取消</Button><Button variant="contained" disabled={loading} onClick={() => void submit()}>{loading ? '导入中' : '导入'}</Button></DialogActions>
  </Dialog>;
}
