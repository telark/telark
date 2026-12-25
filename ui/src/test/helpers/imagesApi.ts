import { http, HttpResponse } from 'msw';
import { DISCOVERY_API, Endpoints } from '../../constants';
import type { ApplicationImages } from '../../features/images/models/images';
import { server } from '../server';

/** Answers `inventory/application` per `name`: a body, or a failure status. Returns the names read. */
export const mockApplicationImages = (
  answers: Record<string, ApplicationImages | number>,
): string[] => {
  const names: string[] = [];
  server.use(
    http.get(`${DISCOVERY_API.BASE_URL}/${Endpoints.IMAGES.APPLICATION.path}`, ({ request }) => {
      const name = new URL(request.url).searchParams.get('name') ?? '';
      names.push(name);
      const answer = answers[name];
      return typeof answer === 'number'
        ? HttpResponse.json({ message: 'refused' }, { status: answer })
        : HttpResponse.json({ data: answer as never });
    }),
  );
  return names;
};
