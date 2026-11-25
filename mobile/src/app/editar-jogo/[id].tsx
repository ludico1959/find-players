import { router, useLocalSearchParams } from 'expo-router';
import { useEffect, useState } from 'react';
import { ActivityIndicator } from 'react-native';

import { getEvent, updateEvent, type EventDetails } from '@/api/events';
import { useSession } from '@/auth/session';
import { EventForm } from '@/components/event-form';
import { FormPage } from '@/components/form-page';
import { describeError } from '@/components/form-screen';
import { ThemedText } from '@/components/themed-text';
import { useTheme } from '@/hooks/use-theme';

// Editar jogo (só o organizador). A API recusa mudanças que deixem inscritos incompatíveis
// e, se abrir vagas, promove a lista de espera automaticamente.
export default function EditEventScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { user } = useSession();
  const theme = useTheme();
  const [event, setEvent] = useState<EventDetails | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    getEvent(id)
      .then(setEvent)
      .catch((e) => setError(describeError(e).message));
  }, [id]);

  if (!user) return null;

  let blocked: string | null = error;
  if (event && event.creator.id !== user.id) blocked = 'Só o organizador pode editar este jogo.';
  else if (event?.status === 'cancelled') blocked = 'Este jogo foi cancelado.';
  else if (event && new Date(event.starts_at) <= new Date()) blocked = 'Este jogo já começou.';

  return (
    <FormPage>
      {blocked ? (
        <ThemedText themeColor="danger">{blocked}</ThemedText>
      ) : !event ? (
        <ActivityIndicator color={theme.primary} />
      ) : (
        <EventForm
          initial={{
            startsAt: new Date(event.starts_at),
            category: event.category,
            gender: event.gender,
            maxPlayers: event.max_players,
            venueId: event.venue.id,
            description: event.description,
          }}
          defaultCategory={user.category}
          submitLabel="Salvar alterações"
          onSubmit={async (input) => {
            await updateEvent(event.id, input);
            if (router.canGoBack()) router.back();
            else router.replace({ pathname: '/evento/[id]', params: { id: event.id } });
          }}
        />
      )}
    </FormPage>
  );
}
