import type { ReactNode } from 'react';

type PageHeaderProps = {
  title: string;
  description?: string;
  /** Shown beside the title, such as an InfoButton. */
  info?: ReactNode;
  actions?: ReactNode;
};

export const PageHeader = ({ title, description, info, actions }: PageHeaderProps) => {
  return (
    <div className="flex flex-col gap-4 border-b pb-6">
      <div className="flex items-start justify-between gap-4">
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <h1 className="text-3xl font-semibold text-foreground md:text-4xl">
              {title}
            </h1>
            {info}
          </div>
          {description ? (
            <p className="mt-2 max-w-2xl text-base text-muted-foreground">
              {description}
            </p>
          ) : null}
        </div>
        {actions ? <div className="flex shrink-0 items-center gap-2">{actions}</div> : null}
      </div>
    </div>
  );
};

export default PageHeader;
