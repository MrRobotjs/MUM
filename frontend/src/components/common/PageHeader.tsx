import type { ReactNode } from 'react';

type PageHeaderProps = {
  title: string;
  /** Text, or a line of parts such as a status. */
  description?: ReactNode;
  /** Shown before the title, such as the app's own icon. */
  icon?: ReactNode;
  /** Shown beside the title, such as an InfoButton. */
  info?: ReactNode;
  actions?: ReactNode;
};

export const PageHeader = ({ title, description, icon, info, actions }: PageHeaderProps) => {
  return (
    <div className="flex flex-col gap-4 border-b pb-6">
      <div className="flex flex-wrap items-start justify-between gap-4 sm:flex-nowrap">
        <div className="min-w-0 flex-1 basis-52 sm:basis-0">
          <div className="flex items-center gap-2">
            {icon}
            <h1 className="text-3xl font-semibold text-foreground md:text-4xl">
              {title}
            </h1>
            {info}
          </div>
          {description ? (
            <div className="mt-2 max-w-2xl text-base text-muted-foreground">
              {description}
            </div>
          ) : null}
        </div>
        {actions ? <div className="flex shrink-0 items-center gap-2">{actions}</div> : null}
      </div>
    </div>
  );
};

export default PageHeader;
