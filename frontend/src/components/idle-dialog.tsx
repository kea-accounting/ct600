import { logout } from "@/lib/api";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

interface IdleSessionDialogProps {
  open: boolean;
  secondsRemaining: number;
  onExtendSession: () => void;
}

export function IdleSessionDialog({
  open,
  secondsRemaining,
  onExtendSession,
}: IdleSessionDialogProps) {
  const minutes = Math.floor(secondsRemaining / 60);
  const seconds = secondsRemaining % 60;
  const formattedTime = `${String(minutes).padStart(2, "0")}:${String(seconds).padStart(2, "0")}`;

  return (
    <Dialog open={open}>
      <DialogContent showCloseButton={false} className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Session Expiring Soon</DialogTitle>
          <DialogDescription>
            You have been inactive for a while. For your security, your session
            will expire in{" "}
            <span className="font-mono font-semibold text-foreground">
              {formattedTime}
            </span>
            .
          </DialogDescription>
        </DialogHeader>
        <DialogFooter className="gap-2 sm:gap-0">
          <Button
            variant="outline"
            onClick={() => void logout()}
            type="button"
          >
            Sign out
          </Button>
          <Button onClick={onExtendSession} type="button">
            Stay Logged In
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
