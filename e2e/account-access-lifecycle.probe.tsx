import { forwardRef, isValidElement, type ComponentProps } from 'react';
import { Dialog as OriginalDialog } from '../web/components/ui/dialog';
import { AlertDialogAction as OriginalAction } from '../web/components/ui/alert-dialog';
export * from '../web/components/ui/dialog';
export * from '../web/components/ui/alert-dialog';

type Close = NonNullable<ComponentProps<typeof OriginalDialog>['onOpenChange']>;
type Action = NonNullable<ComponentProps<typeof OriginalAction>['onClick']>;
export type LifecycleProbe = {
  roots: { kind: 'keys' | 'members'; open: boolean | undefined; callback: Close }[];
  saved: Action[];
  retiredRoot?: Close;
  retiredSaved?: Action;
};
declare global { interface Window { accountAccessLifecycle: LifecycleProbe } }
const probe = () => window.accountAccessLifecycle ??= { roots: [], saved: [] };

// Observe only public primitive props. The real Radix primitives still render
// and handle focus, events, portals and transitions in this fixture.
export function Dialog(props: ComponentProps<typeof OriginalDialog>) {
  const child = isValidElement<{ className?: string }>(props.children) ? props.children : null;
  const kind = child?.props.className?.includes('account-team-dialog') ? 'members' : 'keys';
  if (props.onOpenChange) probe().roots.push({ kind, open: props.open, callback: props.onOpenChange });
  return <OriginalDialog {...props}/>;
}
export const AlertDialogAction = forwardRef<HTMLButtonElement, ComponentProps<typeof OriginalAction>>((props, ref) => {
  if (props.children === '我已保存，关闭' && props.onClick) probe().saved.push(props.onClick);
  return <OriginalAction {...props} ref={ref}/>;
});
