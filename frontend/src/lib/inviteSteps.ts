import { SERVICE_TYPES } from '../config/serviceTypes';
import type { WizardState, WizardStep } from './invitationWizardTypes';

export const serviceName = (type: string) => SERVICE_TYPES.find((service) => service.value === type.toLowerCase())?.label ?? type;

/** What the invite gives access to, or null before that is known. */
export function accessName(servers: { name: string }[]): string | null {
  const names = servers.map((server) => server.name);
  if (names.length === 0) return null;
  if (names.length <= 2) return names.join(' and ');
  return `${names.length} servers`;
}

export const inviteTitle = (servers: { name: string }[]) => {
  const name = accessName(servers);
  return name ? `Get access to ${name}` : 'You’re invited';
};

const isTofa = (step: WizardStep) => step.server_type === 'TOFA';

export const isServerStep = (id: string | null | undefined) => Boolean(id && (id === 'plex' || id.startsWith('server_access_')));

/** Whether the servers are one step with a list below it, so a long invite stays readable. */
export const groupsServers = (steps: WizardStep[]) => steps.length > 4 && steps.filter((step) => isServerStep(step.id)).length > 1;

/** Where a step stands. Tofa still has to send its invitation, so its step is never "Done". */
export const stepStatus = (step: WizardStep, now: boolean) => step.completed ? (isTofa(step) ? 'Email added' : 'Done') : now ? 'Do this now' : 'Not done yet';

export function stepName(step: WizardStep): string {
  switch (step.id) {
    case 'plan': return 'Choose plan';
    case 'discord': return 'Connect Discord';
    case 'user_account': return 'Choose login';
    case 'plex': return 'Connect Plex';
    case 'pay': return 'Pay';
    default: return isTofa(step) ? `${step.name} email` : step.name;
  }
}

function action(step: WizardStep): string {
  switch (step.id) {
    case 'plan': return 'choose a plan';
    case 'discord': return 'connect Discord';
    case 'user_account': return 'choose your login';
    case 'plex': return 'connect Plex';
    case 'pay': return 'pay';
    default: return isTofa(step) ? `add your email for ${step.name}` : `set up ${step.name}`;
  }
}

function finished(step: WizardStep): string {
  switch (step.id) {
    case 'plan': return 'Your plan';
    case 'discord': return 'Discord';
    case 'user_account': return 'Your login';
    case 'plex': return 'Plex';
    default: return step.name;
  }
}

const stepsLeft = (state: WizardState) => state.steps.filter((step) => step.required && !step.completed);

/** What comes after connecting Discord, as in "come back here to connect Plex". */
export function afterDiscord(state: WizardState): string {
  const next = stepsLeft(state).find((step) => step.id !== 'discord');
  return next ? action(next) : 'finish';
}

/** What says that they aren't done, and what is left. */
export function inviteNotice(state: WizardState): { title: string; text: string } {
  const services = [...new Set(state.servers.map((server) => serviceName(server.service_type)))];
  const access = services.length === 1 ? `${services[0]} access` : 'access';
  const title = `You don’t have ${access} yet`;
  if (state.plans.length > 1 && !state.invite.plan) return { title, text: 'Start by choosing a plan. The steps after it depend on your choice.' };
  const left = stepsLeft(state);
  if (left.length === 0) return { title: 'One last press', text: `You don’t have ${access} until you press the button below.` };
  const actions = left.map((step) => action(step));
  if (left.length === 1) {
    const done = state.steps.filter((step) => step.completed && step.id !== 'plan' && !isTofa(step));
    const before = done[done.length - 1];
    if (before) return { title: `${finished(before)} is done. One step left`, text: `You don’t have ${access} until you ${actions[0]} below.` };
    return { title, text: `One step left: ${actions[0]}.` };
  }
  const last = actions.pop();
  return { title, text: `${left.length} steps left: ${actions.join(', ')}, then ${last}.` };
}

/** Connecting Plex is all that is left to do, so the invite finishes by itself after it. */
export const finishesWithPlex = (state: WizardState) =>
  state.servers.length > 0 && state.servers.every((server) => server.service_type === 'PLEX') && !state.account.allowed &&
  !state.steps.some((step) => step.required && !step.completed && step.id !== 'plex');
