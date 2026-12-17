import type { ReactNode } from "react";
import { AlertCircle, CheckCircle2, AlertTriangle } from "lucide-react";

interface AlertProps {
  variant?: "error" | "success" | "warning" | "info";
  title?: string;
  children: ReactNode;
  action?: ReactNode;
  className?: string;
}

const STYLES = {
  error: "border-red-200 bg-red-50 text-red-900",
  warning: "border-amber-200 bg-amber-50 text-amber-900",
  success: "border-emerald-200 bg-emerald-50 text-emerald-900",
  info: "border-sky-200 bg-sky-50 text-sky-900",
};

const ICON_STYLES = {
  error: "text-red-600",
  warning: "text-amber-600",
  success: "text-emerald-600",
  info: "text-sky-600",
};

export function Alert({ variant = "info", title, children, action, className = "" }: AlertProps) {
  const Icon =
    variant === "success" ? CheckCircle2 : variant === "warning" ? AlertTriangle : AlertCircle;

  return (
    <div
      role={variant === "error" || variant === "warning" ? "alert" : "status"}
      className={`rounded-xl border p-4 text-sm ${STYLES[variant]} ${className}`}
    >
      <div className="flex items-start gap-3">
        <Icon className={`mt-0.5 h-4 w-4 shrink-0 ${ICON_STYLES[variant]}`} aria-hidden="true" />
        <div className="min-w-0 flex-1">
          {title ? <p className="font-semibold">{title}</p> : null}
          <div className={title ? "mt-1" : ""}>{children}</div>
          {action ? <div className="mt-2.5">{action}</div> : null}
        </div>
      </div>
    </div>
  );
}
