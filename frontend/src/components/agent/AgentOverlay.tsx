import { useEffect, useRef, type ReactNode } from 'react';
import {
  Avatar,
  Backdrop,
  Box,
  Chip,
  CircularProgress,
  IconButton,
  Paper,
  Stack,
  Tooltip,
  Typography,
  useMediaQuery,
  Zoom,
} from '@mui/material';
import { alpha, useTheme } from '@mui/material/styles';
import AutoAwesomeOutlinedIcon from '@mui/icons-material/AutoAwesomeOutlined';
import CloseIcon from '@mui/icons-material/Close';
import RemoveIcon from '@mui/icons-material/Remove';
import PersonOutlineOutlinedIcon from '@mui/icons-material/PersonOutlineOutlined';

export type AgentChatMessage = {
  id: string;
  actor: 'ai' | 'user' | 'system';
  text: string;
  meta?: string;
  actionType?: string;
  messageType?: string;
  workflowId?: string;
  nodeId?: string;
  createdAt?: string;
  payload?: Record<string, unknown>;
  content?: ReactNode;
  typing?: boolean;
};

type AgentOverlayProps = {
  open: boolean;
  title: string;
  subtitle: string;
  statusLabel?: string;
  loading?: boolean;
  messages: AgentChatMessage[];
  actionArea?: ReactNode;
  onClose: () => void;
  onDiscard?: () => void;
  hideDisabled?: boolean;
  discardDisabled?: boolean;
};

export function AgentOverlay({
  open,
  title,
  subtitle,
  statusLabel,
  loading = false,
  messages,
  actionArea,
  onClose,
  onDiscard,
  hideDisabled = false,
  discardDisabled = false,
}: AgentOverlayProps) {
  const theme = useTheme();
  const mobile = useMediaQuery(theme.breakpoints.down('sm'));
  const reduceMotion = useMediaQuery('(prefers-reduced-motion: reduce)');
  const messagesEndRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!open) {
      return;
    }
    messagesEndRef.current?.scrollIntoView({ block: 'end', behavior: reduceMotion ? 'auto' : 'smooth' });
  }, [messages.length, open, reduceMotion]);

  return (
    <Backdrop
      open={open}
      sx={{
        zIndex: (currentTheme) => currentTheme.zIndex.modal + 3,
        bgcolor: alpha(theme.palette.common.black, 0.34),
        backdropFilter: 'blur(3px)',
        alignItems: 'center',
        justifyContent: 'center',
        px: { xs: 0, sm: 2 },
      }}
    >
      <Zoom
        in={open}
        timeout={reduceMotion ? 0 : { enter: 360, exit: 180 }}
        style={{ transformOrigin: 'center center', transitionDelay: open && !reduceMotion ? '40ms' : '0ms' }}
      >
        <Paper
          elevation={8}
          role="dialog"
          aria-modal="true"
          sx={{
            width: { xs: '100vw', sm: 'min(50vw, 900px)' },
            minWidth: { sm: 680 },
            maxWidth: { xs: '100vw', sm: 960 },
            height: { xs: '100dvh', sm: 'min(84vh, 760px)' },
            maxHeight: { xs: '100dvh', sm: 'calc(100vh - 48px)' },
            borderRadius: { xs: 0, sm: 3 },
            overflow: 'hidden',
            display: 'flex',
            flexDirection: 'column',
            bgcolor: 'background.paper',
            boxShadow: '0 28px 80px rgba(15, 23, 42, 0.28), 0 8px 24px rgba(15, 23, 42, 0.16)',
            willChange: reduceMotion ? 'auto' : 'transform, opacity',
          }}
        >
        <Stack
          direction="row"
          alignItems="center"
          spacing={1.5}
          sx={{
            px: { xs: 2, sm: 2.5 },
            py: 1.75,
            borderBottom: '1px solid',
            borderColor: 'divider',
            bgcolor: (currentTheme) => alpha(currentTheme.palette.background.default, 0.72),
          }}
        >
          <Avatar
            sx={{
              width: 42,
              height: 42,
              bgcolor: 'primary.main',
              color: 'primary.contrastText',
              boxShadow: '0 8px 18px rgba(15, 23, 42, 0.18)',
            }}
          >
            <AutoAwesomeOutlinedIcon fontSize="small" />
          </Avatar>
          <Box sx={{ minWidth: 0, flex: 1 }}>
            <Stack direction="row" spacing={1} alignItems="center" sx={{ minWidth: 0, flexWrap: 'wrap' }}>
              <Typography variant="h2" sx={{ overflowWrap: 'anywhere' }}>
                {title}
              </Typography>
              {statusLabel && <Chip size="small" label={statusLabel} color={loading ? 'info' : 'primary'} />}
            </Stack>
            <Typography variant="body2" color="text.secondary" sx={{ overflowWrap: 'anywhere' }}>
              {subtitle}
            </Typography>
          </Box>
          {loading && <CircularProgress size={22} />}
          <Stack direction="row" spacing={0.5} alignItems="center">
            <Tooltip title="隐藏">
              <span>
                <IconButton onClick={onClose} aria-label="隐藏 Agent" disabled={hideDisabled}>
                  <RemoveIcon />
                </IconButton>
              </span>
            </Tooltip>
            {onDiscard && (
              <Tooltip title="丢弃">
                <span>
                  <IconButton onClick={onDiscard} aria-label="丢弃当前工作流" disabled={discardDisabled}>
                    <CloseIcon />
                  </IconButton>
                </span>
              </Tooltip>
            )}
          </Stack>
        </Stack>

        <Box
          sx={{
            flex: 1,
            minHeight: 0,
            overflowY: 'auto',
            px: { xs: 1.5, sm: 2.5 },
            py: 2,
            bgcolor: (currentTheme) => alpha(currentTheme.palette.background.default, 0.42),
          }}
        >
          <Stack spacing={1.75}>
            {messages.map((message, index) => (
              <Zoom
                key={message.id}
                in
                timeout={reduceMotion ? 0 : 220}
                style={{ transitionDelay: reduceMotion ? '0ms' : `${Math.min(index, 4) * 28}ms` }}
              >
                <Box>
                  <AgentBubble message={message} mobile={mobile} />
                </Box>
              </Zoom>
            ))}
            <Box ref={messagesEndRef} />
          </Stack>
        </Box>

        {actionArea && (
          <Box
            sx={{
              borderTop: '1px solid',
              borderColor: 'divider',
              bgcolor: 'background.paper',
              px: { xs: 1.5, sm: 2.5 },
              py: 1.75,
              boxShadow: '0 -10px 28px rgba(15, 23, 42, 0.06)',
            }}
          >
            {actionArea}
          </Box>
        )}
        </Paper>
      </Zoom>
    </Backdrop>
  );
}

function AgentBubble({ message, mobile }: { message: AgentChatMessage; mobile: boolean }) {
  const isUser = message.actor === 'user';
  const isSystem = message.actor === 'system';
  const avatar = isUser ? <PersonOutlineOutlinedIcon fontSize="small" /> : <AutoAwesomeOutlinedIcon fontSize="small" />;
  return (
    <Stack
      direction="row"
      spacing={1.25}
      justifyContent={isUser ? 'flex-end' : 'flex-start'}
      alignItems="flex-start"
      sx={{ width: '100%' }}
    >
      {!isUser && (
        <Avatar sx={{ width: 34, height: 34, bgcolor: isSystem ? 'text.secondary' : 'primary.main', color: 'primary.contrastText' }}>
          {avatar}
        </Avatar>
      )}
      <Paper
        elevation={0}
        sx={{
          maxWidth: mobile ? 'calc(100vw - 96px)' : '78%',
          px: 1.5,
          py: 1.15,
          borderRadius: 3,
          borderTopRightRadius: isUser ? 1 : 3,
          borderTopLeftRadius: isUser ? 3 : 1,
          bgcolor: isUser ? 'primary.main' : 'background.paper',
          color: isUser ? 'primary.contrastText' : 'text.primary',
          boxShadow: '0 12px 28px rgba(15, 23, 42, 0.10), 0 1px 2px rgba(15, 23, 42, 0.08)',
          border: isUser ? 'none' : '1px solid',
          borderColor: 'divider',
          overflowWrap: 'anywhere',
        }}
      >
        <Stack spacing={message.content ? 1.25 : 0.25}>
          {message.typing ? (
            <Stack direction="row" spacing={1} alignItems="center">
              {message.text && (
                <Typography variant="body2" sx={{ overflowWrap: 'anywhere' }}>
                  {message.text}
                </Typography>
              )}
              <TypingDots />
            </Stack>
          ) : (
            <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>
              {message.text}
            </Typography>
          )}
          {message.meta && (
            <Typography variant="caption" sx={{ opacity: 0.72, overflowWrap: 'anywhere' }}>
              {message.meta}
            </Typography>
          )}
          {message.content}
        </Stack>
      </Paper>
      {isUser && (
        <Avatar sx={{ width: 34, height: 34, bgcolor: 'secondary.main', color: 'secondary.contrastText' }}>
          {avatar}
        </Avatar>
      )}
    </Stack>
  );
}

function TypingDots() {
  return (
    <Stack direction="row" spacing={0.45} aria-label="AI 正在输入" sx={{ alignItems: 'center', py: 0.35 }}>
      {[0, 1, 2].map((index) => (
        <Box
          key={index}
          sx={{
            width: 6,
            height: 6,
            borderRadius: '50%',
            bgcolor: 'text.secondary',
            opacity: 0.45,
            animation: `geopress-agent-typing-dot 960ms ease-in-out ${index * 140}ms infinite`,
            '@media (prefers-reduced-motion: reduce)': {
              animation: 'none',
              opacity: 0.7,
            },
            '@keyframes geopress-agent-typing-dot': {
              '0%, 80%, 100%': {
                transform: 'translateY(0)',
                opacity: 0.38,
              },
              '40%': {
                transform: 'translateY(-3px)',
                opacity: 0.9,
              },
            },
          }}
        />
      ))}
    </Stack>
  );
}
