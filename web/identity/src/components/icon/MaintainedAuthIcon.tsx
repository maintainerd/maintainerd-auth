import { useTranslation } from 'react-i18next'

interface MaintainedAuthIconProps {
  width?: number | string
  height?: number | string
  className?: string
  alt?: string
}

const MaintainedAuthIcon = ({
  width = 24,
  height = 24,
  className = '',
  alt,
}: MaintainedAuthIconProps) => {
  const { t } = useTranslation()
  return (
    <img
      src="/logo.png"
      alt={alt ?? t('components.icon.logoAlt')}
      width={width}
      height={height}
      className={`object-contain ${className}`.trim()}
    />
  )
}

export default MaintainedAuthIcon
