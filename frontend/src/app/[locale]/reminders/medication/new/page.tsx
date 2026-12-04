import { setRequestLocale } from 'next-intl/server';

import { MedicationFormPage } from '@/screens/reminder-medication-form';

import { RouteMessages } from '../../../../RouteMessages';

interface Props {
  params: Promise<{ locale: string }>;
  // `for`: the owner a companion records for / whose record this is (B-N4-06).
  searchParams: Promise<{ from?: string; for?: string; template?: string }>;
  // `template`: a supplement template code (goose 00147 «مکمل‌های من») — a catalog code, never user data.
}

export default async function NewMedicationRoute({ params, searchParams }: Props) {
  const { locale } = await params;
  const { from, for: forParam, template } = await searchParams;
  setRequestLocale(locale);
  return (
    <RouteMessages route="reminderMedForm">
      <MedicationFormPage from={from} forParam={forParam} template={template} />
    </RouteMessages>
  );
}
