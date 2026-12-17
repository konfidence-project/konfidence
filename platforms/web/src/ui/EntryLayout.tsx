import type { ReactNode } from "react";
import { BrandLine } from "./BrandLine";
import { Logo } from "./Logo";

// One layout for every page before login (web spec §5b): a brand panel beside the content from
// 1024 px on, and a strip above it below that. Children stack, so a Button fills the width.
export function EntryLayout(props: { title?: string; subtitle?: string; children?: ReactNode }) {
  return (
    <div className="flex min-h-screen flex-col bg-surface-default">
      <BrandLine />
      <div className="flex flex-1 flex-col lg:flex-row">
        <div className="flex h-16 shrink-0 items-center bg-surface-brand p-4 text-text-primary lg:h-auto lg:w-[560px] lg:p-12">
          <Logo className="h-5 lg:h-6" />
        </div>
        <div className="flex flex-1 justify-center px-4 py-8 lg:items-center lg:p-8">
          <main className="flex w-full max-w-[360px] flex-col gap-6">
            {props.title !== undefined && (
              <div className="flex flex-col gap-2">
                <h1 className="text-heading-h1 text-text-primary">{props.title}</h1>
                {props.subtitle !== undefined && (
                  <p className="text-body-regular text-text-secondary">{props.subtitle}</p>
                )}
              </div>
            )}
            {props.children}
          </main>
        </div>
      </div>
    </div>
  );
}
