import { addIcons } from 'ionicons';
import {
  alertCircleOutline,
  businessOutline,
  checkmarkCircleOutline,
  closeCircleOutline,
  copyOutline,
  desktopOutline,
  enterOutline,
  keyOutline,
  logInOutline,
  mailOutline,
  personAdd,
  personAddOutline,
  refreshOutline,
  shieldCheckmarkOutline,
  timeOutline,
} from 'ionicons/icons';

// Only the icons that Cockpit and the @sneat/auth-ui sign-in screens use by
// name. The whole set would add 0.8 MB to the main script. A test compares this
// list with the templates.
export function registerIonicons(): void {
  addIcons({
    alertCircleOutline,
    businessOutline,
    checkmarkCircleOutline,
    closeCircleOutline,
    copyOutline,
    desktopOutline,
    enterOutline,
    keyOutline,
    logInOutline,
    mailOutline,
    personAdd,
    personAddOutline,
    refreshOutline,
    shieldCheckmarkOutline,
    timeOutline,
  });
}
