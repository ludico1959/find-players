import { router } from 'expo-router';

import { createEvent } from '@/api/events';
import { useSession } from '@/auth/session';
import { EventForm } from '@/components/event-form';
import { FormPage } from '@/components/form-page';

// Criar jogo: o organizador escolhe dia, horário, local (lista fechada) e regras.
export default function NewEventScreen() {
  const { user } = useSession();
  if (!user) return null;

  return (
    <FormPage>
      <EventForm
        defaultCategory={user.category}
        submitLabel="Criar jogo"
        askJoin
        onSubmit={async (input, join) => {
          const ev = await createEvent({ ...input, join });
          // Troca o formulário pelos detalhes do jogo criado.
          router.replace({ pathname: '/evento/[id]', params: { id: ev.id } });
        }}
      />
    </FormPage>
  );
}
